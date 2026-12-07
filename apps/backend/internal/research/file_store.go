package research

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var ErrFileUnavailable = errors.New("research file unavailable")
var ErrUnsafeResearchFile = errors.New("unsafe research file")

type StoredResearchFile struct {
	StoragePath string
	SizeBytes   int64
	Checksum    string
}

type ResearchFileStore interface {
	Open(context.Context, FileDelivery) (*os.File, error)
}

type ResearchFileUploadStore interface {
	Save(context.Context, string, string, string, io.Reader) (StoredResearchFile, error)
	Remove(context.Context, string) error
}

type LocalResearchFileStore struct {
	researchRoot string
	privateRoot  string
	publicRoot   string
}

func NewLocalResearchFileStore(researchRoot, privateRoot, legacyPublicRoot string) (*LocalResearchFileStore, error) {
	research, err := absoluteStorageRoot(researchRoot)
	if err != nil {
		return nil, err
	}
	private, err := absoluteStorageRoot(privateRoot)
	if err != nil {
		return nil, err
	}
	public := ""
	if strings.TrimSpace(legacyPublicRoot) != "" {
		public, err = absoluteStorageRoot(filepath.Join(legacyPublicRoot, "store"))
		if err != nil {
			return nil, err
		}
	}
	return &LocalResearchFileStore{researchRoot: research, privateRoot: private, publicRoot: public}, nil
}

func (store *LocalResearchFileStore) Open(_ context.Context, delivery FileDelivery) (*os.File, error) {
	var root string
	switch delivery.StorageDisk {
	case "research_private":
		root = store.researchRoot
	case "private_local":
		root = filepath.Join(store.privateRoot, "research-files")
	case "local", "public", "upload", "images":
		root = store.publicRoot
	case "legacy_public":
		root = filepath.Dir(store.publicRoot)
	default:
		return nil, ErrFileUnavailable
	}
	if root == "" {
		return nil, ErrFileUnavailable
	}
	path, err := resolveResearchFilePath(root, delivery.StoragePath)
	if err != nil {
		return nil, ErrFileUnavailable
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileUnavailable
	}
	return file, err
}

func (store *LocalResearchFileStore) Save(ctx context.Context, recordID, fileID, extension string, source io.Reader) (StoredResearchFile, error) {
	extension = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(extension, ".")))
	if !validResearchUUID(recordID) || !validResearchUUID(fileID) || extension == "" || strings.ContainsAny(extension, `/\\`) {
		return StoredResearchFile{}, ErrFileUnavailable
	}
	directory := filepath.Join(store.researchRoot, recordID)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return StoredResearchFile{}, err
	}
	temporary, err := os.CreateTemp(directory, ".upload-*")
	if err != nil {
		return StoredResearchFile{}, err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return StoredResearchFile{}, err
	}
	hash := sha256.New()
	detector := &researchMalwareSignatureWriter{}
	written, copyErr := io.Copy(io.MultiWriter(temporary, hash, detector), &contextResearchReader{ctx: ctx, source: source})
	if syncErr := temporary.Sync(); copyErr == nil {
		copyErr = syncErr
	}
	if closeErr := temporary.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return StoredResearchFile{}, copyErr
	}
	if detector.detected {
		return StoredResearchFile{}, ErrUnsafeResearchFile
	}
	finalName := fileID + "." + extension
	finalPath := filepath.Join(directory, finalName)
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return StoredResearchFile{}, err
	}
	return StoredResearchFile{
		StoragePath: filepath.ToSlash(filepath.Join(recordID, finalName)),
		SizeBytes:   written,
		Checksum:    hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

func (store *LocalResearchFileStore) Remove(_ context.Context, storagePath string) error {
	path, err := resolveResearchFilePath(store.researchRoot, storagePath)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type contextResearchReader struct {
	ctx    context.Context
	source io.Reader
}

func (reader *contextResearchReader) Read(buffer []byte) (int, error) {
	select {
	case <-reader.ctx.Done():
		return 0, reader.ctx.Err()
	default:
		return reader.source.Read(buffer)
	}
}

type researchMalwareSignatureWriter struct {
	tail     []byte
	detected bool
}

func (writer *researchMalwareSignatureWriter) Write(value []byte) (int, error) {
	if writer.detected {
		return len(value), nil
	}
	signature := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	window := append(append([]byte(nil), writer.tail...), value...)
	writer.detected = bytes.Contains(window, signature)
	retain := len(signature) - 1
	if retain > len(window) {
		retain = len(window)
	}
	writer.tail = append(writer.tail[:0], window[len(window)-retain:]...)
	return len(value), nil
}

func absoluteStorageRoot(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("research storage root is empty")
	}
	root, err := filepath.Abs(value)
	if err != nil {
		return "", errors.New("research storage root is invalid")
	}
	return root, nil
}

func resolveResearchFilePath(root, relative string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimLeft(strings.TrimSpace(relative), "/\\")))
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", ErrFileUnavailable
	}
	path := filepath.Join(root, cleaned)
	relativeToRoot, err := filepath.Rel(root, path)
	if err != nil || relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) {
		return "", ErrFileUnavailable
	}
	return path, nil
}
