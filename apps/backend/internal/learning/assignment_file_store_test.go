package learning

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestLocalAssignmentFileStoreKeepsValidatedFilesPrivate(t *testing.T) {
	root := t.TempDir()
	store, err := NewLocalAssignmentFileStore(root, "", 1024)
	if err != nil {
		t.Fatal(err)
	}
	content := "%PDF-1.4\nprivate assignment proof\n%%EOF"
	stored, err := store.Store(context.Background(), strings.NewReader(content), "preuve finale.pdf")
	if err != nil {
		t.Fatalf("store valid attachment: %v", err)
	}
	if stored.StorageDisk != "private_local" || stored.StoragePath == "" || len(stored.Checksum) != 64 || stored.SizeBytes != int64(len(content)) || stored.ScanStatus != "ready" {
		t.Fatalf("unexpected stored metadata: %#v", stored)
	}
	info, err := os.Stat(root + string(os.PathSeparator) + strings.ReplaceAll(stored.StoragePath, "/", string(os.PathSeparator)))
	if err != nil {
		t.Fatalf("stat stored attachment: %v", err)
	}
	// NTFS permissions are represented through ACLs and Go reports 0666 even
	// when the inherited Windows ACL protects the private storage directory.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("attachment permissions are too broad: %o", info.Mode().Perm())
	}
	file, err := store.Open(context.Background(), AssignmentAttachmentDownload{
		StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath,
	})
	if err != nil {
		t.Fatalf("open stored attachment: %v", err)
	}
	defer file.Close()
	read, err := io.ReadAll(file)
	if err != nil || string(read) != content {
		t.Fatalf("stored bytes changed: %v %q", err, string(read))
	}
}

func TestLocalAssignmentFileStoreRejectsUnsafeAndOversizedFiles(t *testing.T) {
	store, err := NewLocalAssignmentFileStore(t.TempDir(), "", 16)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Store(context.Background(), strings.NewReader("MZ executable"), "payload.exe"); !errors.Is(err, ErrAssignmentFileInvalid) {
		t.Fatalf("expected executable rejection, got %v", err)
	}
	if _, err := store.Store(context.Background(), strings.NewReader("plain text disguised as pdf"), "fake.pdf"); !errors.Is(err, ErrAssignmentFileInvalid) {
		t.Fatalf("expected MIME mismatch rejection, got %v", err)
	}
	if _, err := store.Store(context.Background(), strings.NewReader(strings.Repeat("a", 17)), "large.txt"); !errors.Is(err, ErrAssignmentFileTooLarge) {
		t.Fatalf("expected size rejection, got %v", err)
	}
	if _, err := store.Open(context.Background(), AssignmentAttachmentDownload{StorageDisk: "private_local", StoragePath: "../../secret"}); !errors.Is(err, ErrAssignmentFileUnavailable) {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}
