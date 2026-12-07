package research

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

type fileDeliveryRepositoryStub struct {
	repositoryStub
	delivery FileDelivery
	metric   FileMetric
	err      error
	recorded bool
}

func (stub *fileDeliveryRepositoryStub) FindFileDelivery(_ context.Context, _, _, _ string) (FileDelivery, error) {
	return stub.delivery, stub.err
}

func (stub *fileDeliveryRepositoryStub) RecordFileMetric(_ context.Context, metric FileMetric) (bool, error) {
	stub.metric = metric
	return stub.recorded, stub.err
}

type researchFileStoreStub struct{ path string }

func (stub researchFileStoreStub) Open(context.Context, FileDelivery) (*os.File, error) {
	return os.Open(stub.path)
}

type researchAuthenticatorStub struct{ principal identity.Principal }

func (stub researchAuthenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session-id", nil
}

func (stub researchAuthenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestResearchFileDeliveryIsAuthorizedAndHardened(t *testing.T) {
	const (
		recordID = "38b25839-9209-47af-a34f-ecfc0f25ea87"
		fileID   = "2cf4c859-4531-4d16-84d5-35898012165d"
	)
	contents := []byte("%PDF-1.4\nvalidated research file\n%%EOF")
	path := filepath.Join(t.TempDir(), "preuve.pdf")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	repository := &fileDeliveryRepositoryStub{delivery: FileDelivery{
		File:     File{PublicID: fileID, Name: "preuve.pdf", MIMEType: "application/pdf", SizeBytes: int64(len(contents)), AccessLevel: "public"},
		RecordID: recordID, RecordStatus: "published", RecordAccessLevel: "public", ScanStatus: "clean",
	}}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableFileDelivery(researchFileStoreStub{path: path}, "metric-secret", false)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/v3/research/"+recordID+"/files/"+fileID+"/view", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	request.Header.Set("User-Agent", "Research QA")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != string(contents) {
		t.Fatalf("expected file bytes, got %d: %q", response.Code, response.Body.String())
	}
	if !strings.HasPrefix(response.Header().Get("Content-Disposition"), "inline") || response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected hardened headers: %#v", response.Header())
	}
	if repository.metric.EventType != "file_view" || len(repository.metric.VisitorHash) != 64 {
		t.Fatalf("file metric was not recorded safely: %#v", repository.metric)
	}
}

func TestResearchFileDeliveryHidesPrivateBlockedAndUnsafeFiles(t *testing.T) {
	const (
		recordID = "38b25839-9209-47af-a34f-ecfc0f25ea87"
		fileID   = "2cf4c859-4531-4d16-84d5-35898012165d"
	)
	path := filepath.Join(t.TempDir(), "preuve.pdf")
	if err := os.WriteFile(path, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		delivery FileDelivery
	}{
		{name: "private", delivery: FileDelivery{File: File{PublicID: fileID, SizeBytes: 7, AccessLevel: "private"}, RecordID: recordID, RecordStatus: "published", ScanStatus: "clean"}},
		{name: "blocked", delivery: FileDelivery{File: File{PublicID: fileID, SizeBytes: 7, AccessLevel: "public"}, RecordID: recordID, RecordStatus: "published", ScanStatus: "clean", Blocked: true}},
		{name: "infected", delivery: FileDelivery{File: File{PublicID: fileID, SizeBytes: 7, AccessLevel: "public"}, RecordID: recordID, RecordStatus: "published", ScanStatus: "infected"}},
		{name: "retracted", delivery: FileDelivery{File: File{PublicID: fileID, SizeBytes: 7, AccessLevel: "public"}, RecordID: recordID, RecordStatus: "retracted", ScanStatus: "clean"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fileDeliveryRepositoryStub{delivery: test.delivery}
			handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableFileDelivery(researchFileStoreStub{path: path}, "metric-secret", false)
			mux := http.NewServeMux()
			handler.RegisterRoutes(mux)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/research/"+recordID+"/files/"+fileID+"/download", nil))
			if response.Code != http.StatusNotFound {
				t.Fatalf("expected hidden file, got %d", response.Code)
			}
		})
	}
}

func TestResearchFileDeliveryAllowsVerifiedSessionAndOwner(t *testing.T) {
	const (
		recordID = "38b25839-9209-47af-a34f-ecfc0f25ea87"
		fileID   = "2cf4c859-4531-4d16-84d5-35898012165d"
		ownerID  = "f93ef2c6-f260-459b-a969-d49c46da7082"
	)
	contents := []byte("authenticated")
	path := filepath.Join(t.TempDir(), "preuve.txt")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		principal identity.Principal
		delivery  FileDelivery
	}{
		{name: "verified authenticated", principal: identity.Principal{ID: "d2485fd0-4d6f-4353-817b-06f4372f6252", Verified: true}, delivery: FileDelivery{File: File{PublicID: fileID, Name: "preuve.txt", MIMEType: "text/plain", SizeBytes: int64(len(contents)), AccessLevel: "authenticated"}, RecordID: recordID, RecordStatus: "published", ScanStatus: "clean"}},
		{name: "owner draft", principal: identity.Principal{ID: ownerID, Verified: true}, delivery: FileDelivery{File: File{PublicID: fileID, Name: "preuve.txt", MIMEType: "text/plain", SizeBytes: int64(len(contents)), AccessLevel: "private"}, RecordID: recordID, RecordOwnerID: ownerID, RecordStatus: "draft", ScanStatus: "clean"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			auth := identity.NewMiddleware(researchAuthenticatorStub{principal: test.principal}, "session", "csrf")
			repository := &fileDeliveryRepositoryStub{delivery: test.delivery}
			handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).EnableFileDelivery(researchFileStoreStub{path: path}, "metric-secret", false)
			mux := http.NewServeMux()
			handler.RegisterRoutes(mux)
			request := httptest.NewRequest(http.MethodGet, "/api/v3/research/"+recordID+"/files/"+fileID+"/download", nil)
			request.AddCookie(&http.Cookie{Name: "session", Value: "valid"})
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Disposition"), "attachment") {
				t.Fatalf("expected authorized download, got %d %#v", response.Code, response.Header())
			}
		})
	}
}

func TestLocalResearchFileStoreRejectsTraversal(t *testing.T) {
	store, err := NewLocalResearchFileStore(t.TempDir(), t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(context.Background(), FileDelivery{StorageDisk: "research_private", StoragePath: "../../secret"}); !errors.Is(err, ErrFileUnavailable) {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}
