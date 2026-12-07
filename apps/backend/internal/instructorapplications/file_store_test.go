package instructorapplications

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestLocalFileStoreKeepsDocumentsPrivateAndRejectsUnsafeContent(t *testing.T) {
	root := t.TempDir()
	store, err := NewLocalFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	applicationID, fileID := uuid.NewString(), uuid.NewString()
	content := []byte("%PDF-1.7\nprivate identity proof")
	stored, err := store.Save(context.Background(), applicationID, fileID, "pdf", bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if stored.SizeBytes != int64(len(content)) || len(stored.Checksum) != 64 || stored.StoragePath != filepath.ToSlash(filepath.Join(applicationID, fileID+".pdf")) {
		t.Fatalf("unexpected stored document %#v", stored)
	}
	if _, err := os.Stat(filepath.Join(root, "instructor-applications", filepath.FromSlash(stored.StoragePath))); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), stored.StoragePath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "instructor-applications", filepath.FromSlash(stored.StoragePath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("private document was not removed: %v", err)
	}

	eicar := "prefix-X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*-suffix"
	if _, err := store.Save(context.Background(), applicationID, uuid.NewString(), "pdf", bytes.NewBufferString(eicar)); !errors.Is(err, ErrUnsafeFile) {
		t.Fatalf("expected EICAR signature rejection, got %v", err)
	}
	if err := store.Remove(context.Background(), "../outside.pdf"); !errors.Is(err, ErrStoragePath) {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}

func TestDocumentSignatureUsesFileContents(t *testing.T) {
	if !validDocumentSignature("pdf", []byte("%PDF-1.7\n")) {
		t.Fatal("valid PDF signature was rejected")
	}
	if validDocumentSignature("pdf", []byte("<html>not a PDF</html>")) {
		t.Fatal("forged PDF extension was accepted")
	}
	if safeFileName("../../identity.pdf") != "identity.pdf" {
		t.Fatalf("unsafe filename was not normalized")
	}
}
