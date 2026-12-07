package research

import (
	"bufio"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var managedResearchFileTypes = map[string]string{
	"pdf":  "application/pdf",
	"txt":  "text/plain",
	"md":   "text/markdown",
	"csv":  "text/csv",
	"json": "application/json",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"png":  "image/png",
	"webp": "image/webp",
	"zip":  "application/zip",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

func (handler *Handler) uploadManagedFile(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validResearchManagedIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "research_not_found", "Publication introuvable.")
		return
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.maximumFileBytes+1024*1024)
	if err := request.ParseMultipartForm(1024 * 1024); err != nil {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "research_file_too_large", "Le fichier dépasse la taille maximale autorisée.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}
	source, header, err := request.FormFile("file")
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "research_file_required", "Sélectionnez un fichier scientifique valide.")
		return
	}
	defer source.Close()

	role := strings.ToLower(strings.TrimSpace(request.FormValue("role")))
	if role == "" {
		role = "supplementary"
	}
	access := strings.ToLower(strings.TrimSpace(request.FormValue("access_level")))
	if access == "" {
		access = "inherit"
	}
	if !researchAllowed(role, []string{"primary", "supplementary", "data"}) ||
		!researchAllowed(access, []string{"inherit", "public", "authenticated", "embargo", "private"}) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le rôle ou le niveau d’accès du fichier est invalide.")
		return
	}
	embargoUntil, validEmbargo := managedFileEmbargo(request.FormValue("embargo_until"), access)
	if !validEmbargo {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "La date de fin d’embargo est invalide.")
		return
	}

	name := safeResearchDownloadName(header.Filename)
	if !researchRuneLength(name, 1, 255) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le nom du fichier est invalide.")
		return
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	authoritativeType, exists := managedResearchFileTypes[extension]
	if !exists || (role == "primary" && extension != "pdf") {
		writeAPIError(writer, http.StatusUnprocessableEntity, "research_file_type", "Ce format de fichier n’est pas autorisé pour ce rôle.")
		return
	}
	buffered := bufio.NewReader(source)
	prefix, err := buffered.Peek(512)
	if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
		handler.internalError(writer, request, "inspect Research upload", err)
		return
	}
	if len(prefix) == 0 || !managedResearchFileSignature(extension, prefix) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "research_file_signature", "Le contenu réel du fichier ne correspond pas au format annoncé.")
		return
	}

	fileID := uuid.NewString()
	stored, err := handler.uploads.Save(request.Context(), identifierForStorage(identifier), fileID, extension, buffered)
	if errors.Is(err, ErrUnsafeResearchFile) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "research_file_infected", "Le fichier contient une signature interdite.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "store Research upload", err)
		return
	}
	removeStored := true
	defer func() {
		if removeStored {
			_ = handler.uploads.Remove(request.Context(), stored.StoragePath)
		}
	}()
	if stored.SizeBytes < 1 || stored.SizeBytes > handler.maximumFileBytes {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "research_file_too_large", "Le fichier dépasse la taille maximale autorisée.")
		return
	}

	scanStatus := "not_configured"
	if handler.requireAntivirus {
		scanStatus = "pending"
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.fileAuthoring.CreateManagedFile(request.Context(), ManagedFileCommand{
		ActorID: principal.ID, Identifier: identifier, IdempotencyKey: key, CanManageAll: researchPrincipalIsAdmin(principal),
		MaximumFiles: handler.maximumFiles,
		Input: ManagedFileInput{PublicID: fileID, StorageDisk: "research_private", StoragePath: stored.StoragePath,
			OriginalName: name, MIMEType: authoritativeType, Extension: extension, SizeBytes: stored.SizeBytes,
			Checksum: stored.Checksum, Role: role, AccessLevel: access, EmbargoUntil: embargoUntil, ScanStatus: scanStatus},
	})
	if handler.writeAuthoringError(writer, request, "register Research upload", err) {
		return
	}
	if result.Reused {
		_ = handler.uploads.Remove(request.Context(), stored.StoragePath)
	} else {
		removeStored = false
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]any{
		"api_version": "v3", "maximum_files": handler.maximumFiles, "maximum_bytes": handler.maximumFileBytes,
	}})
}

func (handler *Handler) deleteManagedFile(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	fileID := strings.TrimSpace(request.PathValue("fileID"))
	if !validResearchManagedIdentifier(identifier) || !validResearchUUID(fileID) {
		writeAPIError(writer, http.StatusNotFound, "research_file_not_found", "Fichier introuvable.")
		return
	}
	key, ok := researchIdempotencyKey(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.fileAuthoring.DeleteManagedFile(request.Context(), ManagedFileDeleteCommand{
		ActorID: principal.ID, Identifier: identifier, FileID: fileID, IdempotencyKey: key, CanManageAll: researchPrincipalIsAdmin(principal),
	})
	if handler.writeAuthoringError(writer, request, "remove Research upload", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func managedResearchFileSignature(extension string, prefix []byte) bool {
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(prefix))
	switch extension {
	case "pdf":
		return detected == "application/pdf" && strings.HasPrefix(string(prefix), "%PDF-")
	case "jpg", "jpeg":
		return detected == "image/jpeg"
	case "png":
		return detected == "image/png"
	case "webp":
		return detected == "image/webp"
	case "zip", "docx", "xlsx", "pptx":
		return detected == "application/zip"
	case "txt", "md", "csv", "json":
		return detected == "text/plain" || detected == "application/json" || detected == "application/octet-stream"
	default:
		return false
	}
}

func managedFileEmbargo(raw, access string) (*time.Time, bool) {
	if access != "embargo" {
		return nil, true
	}
	value, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil || !value.After(time.Now().UTC()) {
		return nil, false
	}
	value = value.UTC()
	return &value, true
}

func identifierForStorage(identifier string) string {
	if validResearchUUID(identifier) {
		return identifier
	}
	digest := uuid.NewSHA1(uuid.NameSpaceURL, []byte("research-record:"+identifier))
	return digest.String()
}
