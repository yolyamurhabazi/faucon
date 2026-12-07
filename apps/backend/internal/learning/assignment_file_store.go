package learning

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultAssignmentFileMaximum int64 = 25 * 1024 * 1024

var (
	ErrAssignmentFileInvalid     = errors.New("assignment attachment is invalid")
	ErrAssignmentFileTooLarge    = errors.New("assignment attachment is too large")
	ErrAssignmentFileUnavailable = errors.New("assignment attachment is unavailable")
)

type AssignmentFileStore interface {
	Store(context.Context, io.Reader, string) (AssignmentAttachmentInput, error)
	StoreFor(context.Context, string, io.Reader, string) (AssignmentAttachmentInput, error)
	Open(context.Context, AssignmentAttachmentDownload) (*os.File, error)
	Delete(context.Context, AssignmentAttachmentInput) error
	MaximumBytes() int64
}

type LocalAssignmentFileStore struct {
	privateRoot string
	legacyRoot  string
	maximum     int64
}

func NewLocalAssignmentFileStore(privateRoot, legacyRoot string, maximum int64) (*LocalAssignmentFileStore, error) {
	if maximum < 1 {
		maximum = defaultAssignmentFileMaximum
	}
	root, err := filepath.Abs(strings.TrimSpace(privateRoot))
	if err != nil || strings.TrimSpace(privateRoot) == "" {
		return nil, errors.New("private assignment storage root is invalid")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create private assignment storage: %w", err)
	}
	legacy := ""
	if strings.TrimSpace(legacyRoot) != "" {
		legacy, err = filepath.Abs(strings.TrimSpace(legacyRoot))
		if err != nil {
			return nil, errors.New("legacy public storage root is invalid")
		}
	}
	return &LocalAssignmentFileStore{privateRoot: root, legacyRoot: legacy, maximum: maximum}, nil
}

func (store *LocalAssignmentFileStore) MaximumBytes() int64 { return store.maximum }

func (store *LocalAssignmentFileStore) Store(ctx context.Context, source io.Reader, originalName string) (AssignmentAttachmentInput, error) {
	return store.StoreFor(ctx, "assignments", source, originalName)
}

func (store *LocalAssignmentFileStore) StoreFor(ctx context.Context, namespace string, source io.Reader, originalName string) (AssignmentAttachmentInput, error) {
	name, extension, err := normalizeAssignmentFilename(originalName)
	if err != nil {
		return AssignmentAttachmentInput{}, err
	}
	select {
	case <-ctx.Done():
		return AssignmentAttachmentInput{}, ctx.Err()
	default:
	}

	datePath := time.Now().UTC().Format("2006/01/02")
	namespace = strings.TrimSpace(namespace)
	if namespace == "" || strings.ContainsAny(namespace, "/\\.") {
		return AssignmentAttachmentInput{}, ErrAssignmentFileInvalid
	}
	directory := filepath.Join(store.privateRoot, filepath.FromSlash(namespace+"/"+datePath))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return AssignmentAttachmentInput{}, fmt.Errorf("create assignment directory: %w", err)
	}
	randomName, err := randomAssignmentFilename(extension)
	if err != nil {
		return AssignmentAttachmentInput{}, err
	}
	fullPath := filepath.Join(directory, randomName)
	file, err := os.OpenFile(fullPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return AssignmentAttachmentInput{}, fmt.Errorf("create assignment attachment: %w", err)
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(fullPath)
		}
	}()

	hash := sha256.New()
	prefix := make([]byte, 512)
	read, readErr := io.ReadFull(source, prefix)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		return AssignmentAttachmentInput{}, fmt.Errorf("read assignment attachment: %w", readErr)
	}
	prefix = prefix[:read]
	if len(prefix) == 0 || !allowedAssignmentMedia(extension, http.DetectContentType(prefix)) {
		return AssignmentAttachmentInput{}, ErrAssignmentFileInvalid
	}
	written, err := io.Copy(io.MultiWriter(file, hash), io.MultiReader(bytes.NewReader(prefix), io.LimitReader(source, store.maximum-int64(len(prefix))+1)))
	if err != nil {
		return AssignmentAttachmentInput{}, fmt.Errorf("write assignment attachment: %w", err)
	}
	if written > store.maximum {
		return AssignmentAttachmentInput{}, ErrAssignmentFileTooLarge
	}
	if err := file.Sync(); err != nil {
		return AssignmentAttachmentInput{}, fmt.Errorf("sync assignment attachment: %w", err)
	}
	if err := file.Close(); err != nil {
		return AssignmentAttachmentInput{}, fmt.Errorf("close assignment attachment: %w", err)
	}
	keep = true
	relative, err := filepath.Rel(store.privateRoot, fullPath)
	if err != nil {
		return AssignmentAttachmentInput{}, err
	}
	return AssignmentAttachmentInput{
		OriginalName: name,
		StorageDisk:  "private_local",
		StoragePath:  filepath.ToSlash(relative),
		MIMEType:     canonicalAssignmentMIME(extension, http.DetectContentType(prefix)),
		SizeBytes:    written,
		Checksum:     hex.EncodeToString(hash.Sum(nil)),
		ScanStatus:   "ready",
	}, nil
}

func (store *LocalAssignmentFileStore) Open(_ context.Context, attachment AssignmentAttachmentDownload) (*os.File, error) {
	var root string
	switch attachment.StorageDisk {
	case "private_local":
		root = store.privateRoot
	case "legacy_public":
		root = store.legacyRoot
	default:
		return nil, ErrAssignmentFileUnavailable
	}
	if root == "" {
		return nil, ErrAssignmentFileUnavailable
	}
	fullPath, err := resolveAssignmentPath(root, attachment.StoragePath)
	if err != nil {
		return nil, ErrAssignmentFileUnavailable
	}
	file, err := os.Open(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrAssignmentFileUnavailable
		}
		return nil, err
	}
	return file, nil
}

func (store *LocalAssignmentFileStore) Delete(_ context.Context, attachment AssignmentAttachmentInput) error {
	if attachment.StorageDisk != "private_local" || strings.TrimSpace(attachment.StoragePath) == "" {
		return nil
	}
	fullPath, err := resolveAssignmentPath(store.privateRoot, attachment.StoragePath)
	if err != nil {
		return err
	}
	err = os.Remove(fullPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func normalizeAssignmentFilename(value string) (string, string, error) {
	name := filepath.Base(strings.TrimSpace(strings.ReplaceAll(value, "\\", "/")))
	if name == "" || name == "." || len([]rune(name)) > 255 || strings.ContainsAny(name, "\r\n\x00") {
		return "", "", ErrAssignmentFileInvalid
	}
	extension := strings.ToLower(filepath.Ext(name))
	if _, ok := assignmentExtensions[extension]; !ok {
		return "", "", ErrAssignmentFileInvalid
	}
	return name, extension, nil
}

func randomAssignmentFilename(extension string) (string, error) {
	buffer := make([]byte, 20)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate assignment filename: %w", err)
	}
	return hex.EncodeToString(buffer) + extension, nil
}

func resolveAssignmentPath(root, relative string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimLeft(strings.TrimSpace(relative), "/\\")))
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", ErrAssignmentFileUnavailable
	}
	fullPath := filepath.Join(root, cleaned)
	rel, err := filepath.Rel(root, fullPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrAssignmentFileUnavailable
	}
	return fullPath, nil
}

func allowedAssignmentMedia(extension, detected string) bool {
	allowed := assignmentExtensions[extension]
	for _, value := range allowed {
		if strings.EqualFold(value, detected) {
			return true
		}
	}
	return false
}

func canonicalAssignmentMIME(extension, detected string) string {
	if value := mime.TypeByExtension(extension); value != "" {
		return strings.Split(value, ";")[0]
	}
	return detected
}

var assignmentExtensions = map[string][]string{
	".pdf":  {"application/pdf"},
	".txt":  {"text/plain; charset=utf-8", "text/plain; charset=us-ascii", "application/octet-stream"},
	".csv":  {"text/plain; charset=utf-8", "text/plain; charset=us-ascii", "text/csv; charset=utf-8", "application/octet-stream"},
	".doc":  {"application/msword", "application/octet-stream", "application/x-ole-storage"},
	".docx": {"application/zip", "application/octet-stream"},
	".xls":  {"application/vnd.ms-excel", "application/octet-stream", "application/x-ole-storage"},
	".xlsx": {"application/zip", "application/octet-stream"},
	".ppt":  {"application/vnd.ms-powerpoint", "application/octet-stream", "application/x-ole-storage"},
	".pptx": {"application/zip", "application/octet-stream"},
	".zip":  {"application/zip", "application/octet-stream"},
	".png":  {"image/png"},
	".jpg":  {"image/jpeg"},
	".jpeg": {"image/jpeg"},
	".webp": {"image/webp"},
}
