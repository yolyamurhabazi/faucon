package research

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

type managedFileRepositoryStub struct {
	repositoryStub
	created ManagedFileCommand
	deleted ManagedFileDeleteCommand
	err     error
}

func (stub *managedFileRepositoryStub) CreateManagedFile(_ context.Context, command ManagedFileCommand) (ManagedFileMutation, error) {
	stub.created = command
	if stub.err != nil {
		return ManagedFileMutation{}, stub.err
	}
	return ManagedFileMutation{File: File{PublicID: command.Input.PublicID, Role: command.Input.Role, Name: command.Input.OriginalName,
		MIMEType: command.Input.MIMEType, SizeBytes: command.Input.SizeBytes, AccessLevel: command.Input.AccessLevel,
		EmbargoUntil: command.Input.EmbargoUntil, ScanStatus: command.Input.ScanStatus}}, nil
}

func (stub *managedFileRepositoryStub) DeleteManagedFile(_ context.Context, command ManagedFileDeleteCommand) (ManagedFileMutation, error) {
	stub.deleted = command
	return ManagedFileMutation{File: File{PublicID: command.FileID}}, stub.err
}

func TestManagedResearchFileUploadStreamsValidatesAndStores(t *testing.T) {
	const recordID = "38b25839-9209-47af-a34f-ecfc0f25ea87"
	root := t.TempDir()
	store, err := NewLocalResearchFileStore(filepath.Join(root, "research"), filepath.Join(root, "private"), filepath.Join(root, "public"))
	if err != nil {
		t.Fatal(err)
	}
	repository := &managedFileRepositoryStub{}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: identity.Principal{
		ID: "f93ef2c6-f260-459b-a969-d49c46da7082", Verified: true, Permissions: []string{"panel_research_create"},
	}}, "session", "csrf")
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).
		EnableFileDelivery(store, "metric-key", false).ConfigureFileAuthoring(1024*1024, 10)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", "preuve.pdf")
	if err != nil {
		t.Fatal(err)
	}
	contents := []byte("%PDF-1.4\nvalidated upload\n%%EOF\n")
	if _, err := part.Write(contents); err != nil {
		t.Fatal(err)
	}
	_ = form.WriteField("role", "primary")
	_ = form.WriteField("access_level", "inherit")
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/research/"+recordID+"/files", body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("X-CSRF-Token", "csrf-value")
	request.Header.Set("Idempotency-Key", "test-idempotency-key-one")
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-value"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected upload 201, got %d: %s", response.Code, response.Body.String())
	}
	if repository.created.Input.MIMEType != "application/pdf" || repository.created.Input.ScanStatus != "not_configured" || repository.created.Input.SizeBytes != int64(len(contents)) {
		t.Fatalf("unexpected upload command: %#v", repository.created.Input)
	}
	path := filepath.Join(root, "research", filepath.FromSlash(repository.created.Input.StoragePath))
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, contents) {
		t.Fatalf("stored bytes mismatch: %v", err)
	}
}

func TestManagedResearchFileUploadRejectsSpoofedAndUnsafeContent(t *testing.T) {
	store, err := NewLocalResearchFileStore(t.TempDir(), t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(context.Background(), "38b25839-9209-47af-a34f-ecfc0f25ea87", "2cf4c859-4531-4d16-84d5-35898012165d", "txt",
		strings.NewReader("X5O!P%@AP[4\\PZX54(P^)7CC)7}$"+"EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")); !errors.Is(err, ErrUnsafeResearchFile) {
		t.Fatalf("expected malware signature rejection, got %v", err)
	}
	if managedResearchFileSignature("pdf", []byte("plain text pretending to be a PDF")) {
		t.Fatal("spoofed PDF signature was accepted")
	}
}

func TestManagedResearchFileDeleteRequiresScopedMutation(t *testing.T) {
	const (
		recordID = "38b25839-9209-47af-a34f-ecfc0f25ea87"
		fileID   = "2cf4c859-4531-4d16-84d5-35898012165d"
	)
	store, err := NewLocalResearchFileStore(t.TempDir(), t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repository := &managedFileRepositoryStub{}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: identity.Principal{
		ID: "f93ef2c6-f260-459b-a969-d49c46da7082", Verified: true, Permissions: []string{"panel_research_create"},
	}}, "session", "csrf")
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).EnableFileDelivery(store, "metric-key", false)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodDelete, "/api/v3/me/research/"+recordID+"/files/"+fileID, nil)
	request.Header.Set("X-CSRF-Token", "csrf-value")
	request.Header.Set("Idempotency-Key", "test-idempotency-key-one")
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-value"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.deleted.FileID != fileID || repository.deleted.Identifier != recordID {
		t.Fatalf("unexpected delete result %d: %#v", response.Code, repository.deleted)
	}
}
