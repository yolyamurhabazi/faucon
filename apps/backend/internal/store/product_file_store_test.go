package store

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

func TestLocalProductFileStoreValidatesAndProtectsFiles(t *testing.T) {
	storage, err := NewLocalProductFileStore(t.TempDir(), "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	contents := []byte("%PDF-1.4\nprivate product\n%%EOF")
	stored, err := storage.Store(context.Background(), bytes.NewReader(contents), "guide.pdf", "pdf")
	if err != nil {
		t.Fatal(err)
	}
	if stored.StorageDisk != "private_local" || stored.StoragePath == "" || stored.Checksum == "" || stored.SizeBytes != int64(len(contents)) || stored.MIMEType != "application/pdf" {
		t.Fatalf("unexpected stored file: %#v", stored)
	}
	file, err := storage.Open(context.Background(), ProductFileDownload{ProductFile: ProductFile{StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath}})
	if err != nil {
		t.Fatal(err)
	}
	read, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || !bytes.Equal(read, contents) {
		t.Fatalf("stored bytes changed: %q, %v", read, err)
	}
	if err := storage.Delete(context.Background(), ProductFile{StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath}); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Open(context.Background(), ProductFileDownload{ProductFile: ProductFile{StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath}}); !errors.Is(err, ErrFileUnavailable) {
		t.Fatalf("deleted file remains available: %v", err)
	}
	if _, err := storage.Store(context.Background(), bytes.NewReader([]byte("not a pdf")), "fake.pdf", "pdf"); !errors.Is(err, ErrFileInvalid) {
		t.Fatalf("forged MIME accepted: %v", err)
	}
	if _, err := storage.Store(context.Background(), bytes.NewReader(contents), "guide.pdf", "video"); !errors.Is(err, ErrFileInvalid) {
		t.Fatalf("kind mismatch accepted: %v", err)
	}
}

func TestLocalProductFileStoreRejectsOversizedFiles(t *testing.T) {
	storage, err := NewLocalProductFileStore(t.TempDir(), "", 16)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Store(context.Background(), bytes.NewReader([]byte("%PDF-1.4\nthis is larger than sixteen bytes")), "large.pdf", "pdf"); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized file accepted: %v", err)
	}
}
