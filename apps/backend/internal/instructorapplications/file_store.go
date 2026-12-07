package instructorapplications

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

	"github.com/google/uuid"
)

type LocalFileStore struct {
	root string
}

func NewLocalFileStore(privateRoot string) (*LocalFileStore, error) {
	privateRoot = strings.TrimSpace(privateRoot)
	if privateRoot == "" {
		return nil, errors.New("private storage root is empty")
	}
	root, err := filepath.Abs(filepath.Join(privateRoot, "instructor-applications"))
	if err != nil {
		return nil, errors.New("private instructor application storage root is invalid")
	}
	return &LocalFileStore{root: root}, nil
}

func (store *LocalFileStore) Save(ctx context.Context, applicationID, fileID, extension string, source io.Reader) (StoredFile, error) {
	if uuid.Validate(applicationID) != nil || uuid.Validate(fileID) != nil {
		return StoredFile{}, ErrStoragePath
	}
	extension = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(extension, ".")))
	if extension == "" || strings.ContainsAny(extension, `/\\`) {
		return StoredFile{}, ErrStoragePath
	}
	directory := filepath.Join(store.root, applicationID)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return StoredFile{}, err
	}
	temporary, err := os.CreateTemp(directory, ".upload-*")
	if err != nil {
		return StoredFile{}, err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return StoredFile{}, err
	}
	hash := sha256.New()
	detector := &malwareSignatureWriter{}
	written, copyErr := io.Copy(io.MultiWriter(temporary, hash, detector), &contextReader{ctx: ctx, source: source})
	if syncErr := temporary.Sync(); copyErr == nil {
		copyErr = syncErr
	}
	if closeErr := temporary.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return StoredFile{}, copyErr
	}
	if detector.detected {
		return StoredFile{}, ErrUnsafeFile
	}
	finalName := fileID + "." + extension
	finalPath := filepath.Join(directory, finalName)
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return StoredFile{}, err
	}
	return StoredFile{
		StoragePath: filepath.ToSlash(filepath.Join(applicationID, finalName)),
		SizeBytes:   written,
		Checksum:    hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

func (store *LocalFileStore) Remove(_ context.Context, storagePath string) error {
	path, err := store.resolve(storagePath)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (store *LocalFileStore) Open(ctx context.Context, storagePath string) (io.ReadCloser, error) {
	path, err := store.resolve(storagePath)
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileNotFound
	}
	return file, err
}

func (store *LocalFileStore) resolve(relative string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimLeft(strings.TrimSpace(relative), "/\\")))
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", ErrStoragePath
	}
	path := filepath.Join(store.root, cleaned)
	relativeToRoot, err := filepath.Rel(store.root, path)
	if err != nil || relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) {
		return "", ErrStoragePath
	}
	return path, nil
}

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (reader *contextReader) Read(buffer []byte) (int, error) {
	select {
	case <-reader.ctx.Done():
		return 0, reader.ctx.Err()
	default:
		return reader.source.Read(buffer)
	}
}

type malwareSignatureWriter struct {
	tail     []byte
	detected bool
}

func (writer *malwareSignatureWriter) Write(value []byte) (int, error) {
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
