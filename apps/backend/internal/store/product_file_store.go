package store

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

const defaultProductFileMaximum int64 = 100 * 1024 * 1024

type ProductFileStore interface {
	Store(context.Context, io.Reader, string, string) (ProductFileInput, error)
	Open(context.Context, ProductFileDownload) (*os.File, error)
	Delete(context.Context, ProductFile) error
	MaximumBytes() int64
}

type LocalProductFileStore struct {
	root       string
	legacyRoot string
	maximum    int64
}

func NewLocalProductFileStore(privateRoot, legacyRoot string, maximum int64) (*LocalProductFileStore, error) {
	if maximum < 1 {
		maximum = defaultProductFileMaximum
	}
	base, err := filepath.Abs(strings.TrimSpace(privateRoot))
	if err != nil || strings.TrimSpace(privateRoot) == "" {
		return nil, errors.New("private product storage root is invalid")
	}
	root := filepath.Join(base, "product-files")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create private product storage: %w", err)
	}
	legacy := ""
	if strings.TrimSpace(legacyRoot) != "" {
		legacy, err = filepath.Abs(strings.TrimSpace(legacyRoot))
		if err != nil {
			return nil, errors.New("legacy product storage root is invalid")
		}
	}
	return &LocalProductFileStore{root: root, legacyRoot: legacy, maximum: maximum}, nil
}

func (store *LocalProductFileStore) MaximumBytes() int64 { return store.maximum }

func (store *LocalProductFileStore) Store(ctx context.Context, source io.Reader, originalName, fileKind string) (ProductFileInput, error) {
	name, extension, err := normalizeProductFilename(originalName)
	if err != nil || !productKindAllowsExtension(fileKind, extension) {
		return ProductFileInput{}, ErrFileInvalid
	}
	select {
	case <-ctx.Done():
		return ProductFileInput{}, ctx.Err()
	default:
	}
	directory := filepath.Join(store.root, time.Now().UTC().Format("2006/01/02"))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return ProductFileInput{}, fmt.Errorf("create product file directory: %w", err)
	}
	randomName, err := randomProductFilename(extension)
	if err != nil {
		return ProductFileInput{}, err
	}
	fullPath := filepath.Join(directory, randomName)
	file, err := os.OpenFile(fullPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return ProductFileInput{}, fmt.Errorf("create product file: %w", err)
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(fullPath)
		}
	}()

	prefix := make([]byte, 512)
	read, readErr := io.ReadFull(source, prefix)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		return ProductFileInput{}, fmt.Errorf("read product file: %w", readErr)
	}
	prefix = prefix[:read]
	detected := http.DetectContentType(prefix)
	if len(prefix) == 0 || !allowedProductMedia(extension, detected) {
		return ProductFileInput{}, ErrFileInvalid
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hash), io.MultiReader(bytes.NewReader(prefix), io.LimitReader(source, store.maximum-int64(len(prefix))+1)))
	if err != nil {
		return ProductFileInput{}, fmt.Errorf("write product file: %w", err)
	}
	if written > store.maximum {
		return ProductFileInput{}, ErrFileTooLarge
	}
	if err := file.Sync(); err != nil {
		return ProductFileInput{}, fmt.Errorf("sync product file: %w", err)
	}
	if err := file.Close(); err != nil {
		return ProductFileInput{}, fmt.Errorf("close product file: %w", err)
	}
	keep = true
	relative, err := filepath.Rel(store.root, fullPath)
	if err != nil {
		return ProductFileInput{}, err
	}
	return ProductFileInput{
		FileKind:     strings.TrimSpace(fileKind),
		OriginalName: name,
		StorageDisk:  "private_local",
		StoragePath:  filepath.ToSlash(relative),
		MIMEType:     canonicalProductMIME(extension, detected),
		Extension:    strings.TrimPrefix(extension, "."),
		Checksum:     hex.EncodeToString(hash.Sum(nil)),
		SizeBytes:    written,
		ScanStatus:   "ready",
	}, nil
}

func (store *LocalProductFileStore) Open(_ context.Context, download ProductFileDownload) (*os.File, error) {
	root := store.root
	if download.StorageDisk == "legacy_public" {
		root = store.legacyRoot
	} else if download.StorageDisk != "private_local" {
		return nil, ErrFileUnavailable
	}
	if root == "" {
		return nil, ErrFileUnavailable
	}
	fullPath, err := resolveProductFilePath(root, download.StoragePath)
	if err != nil {
		return nil, ErrFileUnavailable
	}
	file, err := os.Open(fullPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileUnavailable
	}
	return file, err
}

func (store *LocalProductFileStore) Delete(_ context.Context, file ProductFile) error {
	if file.StorageDisk != "private_local" || strings.TrimSpace(file.StoragePath) == "" {
		return nil
	}
	fullPath, err := resolveProductFilePath(store.root, file.StoragePath)
	if err != nil {
		return err
	}
	err = os.Remove(fullPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func normalizeProductFilename(value string) (string, string, error) {
	name := filepath.Base(strings.TrimSpace(strings.ReplaceAll(value, "\\", "/")))
	if name == "" || name == "." || len([]rune(name)) > 255 || strings.ContainsAny(name, "\r\n\x00") {
		return "", "", ErrFileInvalid
	}
	extension := strings.ToLower(filepath.Ext(name))
	if _, ok := productFileExtensions[extension]; !ok {
		return "", "", ErrFileInvalid
	}
	return name, extension, nil
}

func randomProductFilename(extension string) (string, error) {
	buffer := make([]byte, 20)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate product filename: %w", err)
	}
	return hex.EncodeToString(buffer) + extension, nil
}

func resolveProductFilePath(root, relative string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimLeft(strings.TrimSpace(relative), "/\\")))
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", ErrFileUnavailable
	}
	fullPath := filepath.Join(root, cleaned)
	relativeToRoot, err := filepath.Rel(root, fullPath)
	if err != nil || relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) {
		return "", ErrFileUnavailable
	}
	return fullPath, nil
}

func productKindAllowsExtension(kind, extension string) bool {
	allowed, ok := productFileKinds[strings.TrimSpace(kind)]
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if candidate == extension {
			return true
		}
	}
	return false
}

func allowedProductMedia(extension, detected string) bool {
	for _, value := range productFileExtensions[extension] {
		if strings.EqualFold(value, detected) {
			return true
		}
	}
	return false
}

func canonicalProductMIME(extension, detected string) string {
	if value := mime.TypeByExtension(extension); value != "" {
		return strings.Split(value, ";")[0]
	}
	return detected
}

var productFileKinds = map[string][]string{
	"pdf":        {".pdf"},
	"powerpoint": {".ppt", ".pptx"},
	"sound":      {".mp3", ".wav", ".ogg", ".aac"},
	"video":      {".mp4", ".mov", ".webm"},
	"image":      {".jpg", ".jpeg", ".png", ".gif", ".webp"},
	"archive":    {".zip", ".rar", ".7z", ".tar", ".gz"},
	"document":   {".txt", ".csv", ".doc", ".docx", ".xls", ".xlsx"},
	"project":    {".zip", ".json", ".txt"},
}

var productFileExtensions = map[string][]string{
	".pdf":  {"application/pdf"},
	".ppt":  {"application/vnd.ms-powerpoint", "application/octet-stream", "application/x-ole-storage"},
	".pptx": {"application/zip", "application/octet-stream"},
	".mp3":  {"audio/mpeg", "application/octet-stream"},
	".wav":  {"audio/wave", "audio/wav", "audio/x-wav", "application/octet-stream"},
	".ogg":  {"audio/ogg", "application/ogg", "application/octet-stream"},
	".aac":  {"audio/aac", "application/octet-stream"},
	".mp4":  {"video/mp4", "application/octet-stream"},
	".mov":  {"video/quicktime", "application/octet-stream"},
	".webm": {"video/webm", "application/octet-stream"},
	".jpg":  {"image/jpeg"},
	".jpeg": {"image/jpeg"},
	".png":  {"image/png"},
	".gif":  {"image/gif"},
	".webp": {"image/webp"},
	".zip":  {"application/zip", "application/octet-stream"},
	".rar":  {"application/vnd.rar", "application/octet-stream"},
	".7z":   {"application/x-7z-compressed", "application/octet-stream"},
	".tar":  {"application/x-tar", "application/octet-stream"},
	".gz":   {"application/gzip", "application/octet-stream"},
	".txt":  {"text/plain; charset=utf-8", "text/plain; charset=us-ascii", "application/octet-stream"},
	".csv":  {"text/plain; charset=utf-8", "text/plain; charset=us-ascii", "text/csv; charset=utf-8", "application/octet-stream"},
	".doc":  {"application/msword", "application/octet-stream", "application/x-ole-storage"},
	".docx": {"application/zip", "application/octet-stream"},
	".xls":  {"application/vnd.ms-excel", "application/octet-stream", "application/x-ole-storage"},
	".xlsx": {"application/zip", "application/octet-stream"},
	".json": {"application/json", "text/plain; charset=utf-8", "application/octet-stream"},
}
