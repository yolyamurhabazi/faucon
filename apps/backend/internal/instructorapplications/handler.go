package instructorapplications

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var allowedDocumentTypes = map[string]string{
	"pdf":  "application/pdf",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"png":  "image/png",
}

type Handler struct {
	repository       Repository
	administration   AdministrationRepository
	auth             *identity.Middleware
	logger           *slog.Logger
	files            FileStore
	privateFiles     PrivateFileStore
	maximumFileBytes int64
	requireAntivirus bool
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger, files FileStore, maximumFileBytes int64, requireAntivirus bool) *Handler {
	if maximumFileBytes < 1 {
		maximumFileBytes = 10 * 1024 * 1024
	}
	handler := &Handler{repository: repository, auth: auth, logger: logger, files: files, maximumFileBytes: maximumFileBytes, requireAntivirus: requireAntivirus}
	if privateFiles, ok := files.(PrivateFileStore); ok {
		handler.privateFiles = privateFiles
	}
	return handler
}

func (handler *Handler) EnableAdministration(repository AdministrationRepository) *Handler {
	handler.administration = repository
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/me/instructor-application", handler.read(http.HandlerFunc(handler.workspace)))
	mux.Handle("PUT /api/v3/me/instructor-application", handler.mutation(http.HandlerFunc(handler.saveDraft)))
	mux.Handle("POST /api/v3/me/instructor-application/files", handler.mutation(http.HandlerFunc(handler.addFile)))
	mux.Handle("DELETE /api/v3/me/instructor-application/files/{fileID}", handler.mutation(http.HandlerFunc(handler.deleteFile)))
	mux.Handle("POST /api/v3/me/instructor-application/submit", handler.mutation(http.HandlerFunc(handler.submit)))
	if handler.administration != nil {
		handler.registerAdministrationRoutes(mux)
	}
}

func (handler *Handler) read(next http.Handler) http.Handler {
	if handler.auth == nil {
		return next
	}
	return handler.auth.RequireSession(identity.RequireVerified(next))
}

func (handler *Handler) mutation(next http.Handler) http.Handler {
	if handler.auth == nil {
		return next
	}
	return handler.auth.RequireMutation(identity.RequireVerified(next))
}

func (handler *Handler) workspace(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Workspace(request.Context(), principal.ID, request.Header.Get("Accept-Language"), handler.filePolicy())
	if handler.writeError(writer, request, "load instructor application", err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) saveDraft(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input DraftInput
	if !decodeJSON(writer, request, 32*1024, &input) {
		return
	}
	input.RequestedRole = strings.ToLower(strings.TrimSpace(input.RequestedRole))
	input.Description = strings.TrimSpace(input.Description)
	var categoriesValid bool
	input.CategoryIDs, categoriesValid = normalizeUUIDs(input.CategoryIDs)
	if !categoriesValid || (input.RequestedRole != "teacher" && input.RequestedRole != "organization") || utf8.RuneCountInString(input.Description) > 4000 || len(input.CategoryIDs) < 1 || len(input.CategoryIDs) > 20 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Choisissez un rôle, au moins un domaine valide et une description de 4 000 caractères maximum.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SaveDraft(request.Context(), DraftCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input})
	if handler.writeError(writer, request, "save instructor application", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addFile(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.maximumFileBytes+1024*1024)
	if err := request.ParseMultipartForm(1024 * 1024); err != nil {
		writeError(writer, http.StatusRequestEntityTooLarge, "file_too_large", "Le document dépasse la taille maximale autorisée.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}
	purpose := strings.ToLower(strings.TrimSpace(request.FormValue("purpose")))
	if purpose != "identity_scan" && purpose != "certificate" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le type de document est invalide.")
		return
	}
	source, header, err := request.FormFile("file")
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "file_required", "Sélectionnez un document valide.")
		return
	}
	defer source.Close()
	name := safeFileName(header.Filename)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le nom du document est invalide.")
		return
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	mimeType, exists := allowedDocumentTypes[extension]
	if !exists {
		writeError(writer, http.StatusUnprocessableEntity, "file_type_invalid", "Formats autorisés : PDF, JPG et PNG.")
		return
	}
	buffered := bufio.NewReader(source)
	prefix, err := buffered.Peek(512)
	if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
		handler.internalError(writer, request, "inspect instructor document", err)
		return
	}
	if len(prefix) == 0 || !validDocumentSignature(extension, prefix) {
		writeError(writer, http.StatusUnprocessableEntity, "file_signature_invalid", "Le contenu réel du document ne correspond pas à son extension.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Workspace(request.Context(), principal.ID, "fr", handler.filePolicy())
	if err != nil || workspace.Application == nil {
		if errors.Is(err, ErrNotFound) || workspace.Application == nil {
			writeError(writer, http.StatusConflict, "draft_required", "Enregistrez d’abord les informations de votre candidature.")
			return
		}
		handler.internalError(writer, request, "load instructor application for upload", err)
		return
	}
	fileID := uuid.NewString()
	stored, err := handler.files.Save(request.Context(), workspace.Application.PublicID, fileID, extension, buffered)
	if errors.Is(err, ErrUnsafeFile) {
		writeError(writer, http.StatusUnprocessableEntity, "file_infected", "Le document contient une signature interdite.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "store instructor document", err)
		return
	}
	removeNew := true
	defer func() {
		if removeNew {
			_ = handler.files.Remove(request.Context(), stored.StoragePath)
		}
	}()
	if stored.SizeBytes < 1 || stored.SizeBytes > handler.maximumFileBytes {
		writeError(writer, http.StatusRequestEntityTooLarge, "file_too_large", "Le document dépasse la taille maximale autorisée.")
		return
	}
	scanStatus := "not_configured"
	if handler.requireAntivirus {
		scanStatus = "pending"
	}
	result, err := handler.repository.AddFile(request.Context(), FileCommand{ActorID: principal.ID, IdempotencyKey: key, Input: StoredFileInput{
		PublicID: fileID, Purpose: purpose, StorageDisk: "instructor_private", StoragePath: stored.StoragePath,
		OriginalName: name, MIMEType: mimeType, Extension: extension, SizeBytes: stored.SizeBytes, Checksum: stored.Checksum, ScanStatus: scanStatus,
	}})
	if handler.writeError(writer, request, "register instructor document", err) {
		return
	}
	if result.Reused {
		_ = handler.files.Remove(request.Context(), stored.StoragePath)
	} else {
		removeNew = false
		if result.RemovedPath != "" {
			_ = handler.files.Remove(request.Context(), result.RemovedPath)
		}
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]any{"api_version": "v3", "file_policy": handler.filePolicy()}})
}

func (handler *Handler) deleteFile(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	fileID := strings.TrimSpace(request.PathValue("fileID"))
	if uuid.Validate(fileID) != nil {
		writeError(writer, http.StatusNotFound, "file_not_found", "Document introuvable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.DeleteFile(request.Context(), DeleteFileCommand{ActorID: principal.ID, FileID: fileID, IdempotencyKey: key})
	if handler.writeError(writer, request, "delete instructor document", err) {
		return
	}
	if result.RemovedPath != "" {
		_ = handler.files.Remove(request.Context(), result.RemovedPath)
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submit(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input map[string]any
	if !decodeJSON(writer, request, 1024, &input) || len(input) != 0 {
		if input != nil && len(input) != 0 {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Cette action n’accepte aucun champ.")
		}
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Submit(request.Context(), SubmitCommand{ActorID: principal.ID, IdempotencyKey: key})
	if handler.writeError(writer, request, "submit instructor application", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) filePolicy() FilePolicy {
	return FilePolicy{MaximumBytes: handler.maximumFileBytes, Extensions: []string{"pdf", "jpg", "jpeg", "png"}, IdentityRequired: true, CertificateRequired: false}
}

func (handler *Handler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "application_not_found", "Candidature introuvable.")
	case errors.Is(err, ErrFileNotFound):
		writeError(writer, http.StatusNotFound, "file_not_found", "Document introuvable.")
	case errors.Is(err, ErrStateConflict):
		writeError(writer, http.StatusConflict, "application_state_conflict", "La candidature ne peut plus être modifiée dans son état actuel.")
	case errors.Is(err, ErrInvalidCategories):
		writeError(writer, http.StatusUnprocessableEntity, "categories_invalid", "Un ou plusieurs domaines sélectionnés sont invalides.")
	case errors.Is(err, ErrRequirements):
		writeError(writer, http.StatusUnprocessableEntity, "requirements_incomplete", "Ajoutez au moins un domaine et une pièce d’identité valide avant l’envoi.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence a déjà été utilisée avec une autre requête.")
	case errors.Is(err, ErrIdempotencyBusy):
		writeError(writer, http.StatusConflict, "mutation_in_progress", "Cette opération est déjà en cours.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "La candidature est temporairement indisponible.")
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "Une clé d’idempotence UUID est obligatoire.")
		return "", false
	}
	return key, true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, maximum))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête est invalide.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La requête doit contenir un seul objet JSON.")
		return false
	}
	return true
}

func normalizeUUIDs(values []string) ([]string, bool) {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if uuid.Validate(value) != nil {
			return nil, false
		}
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result, true
}

func safeFileName(value string) string {
	value = filepath.Base(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"))
	value = strings.Map(func(character rune) rune {
		if unicode.IsControl(character) || character == '/' || character == '\\' {
			return -1
		}
		return character
	}, value)
	return strings.TrimSpace(value)
}

func validDocumentSignature(extension string, prefix []byte) bool {
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(prefix))
	switch extension {
	case "pdf":
		return detected == "application/pdf" && strings.HasPrefix(string(prefix), "%PDF-")
	case "jpg", "jpeg":
		return detected == "image/jpeg"
	case "png":
		return detected == "image/png"
	default:
		return false
	}
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
