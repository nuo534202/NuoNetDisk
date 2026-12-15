package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

func (s *FileService) CheckUploadFolder(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID) error {
	if parentID == nil {
		return nil
	}
	folder, err := s.folderRepo.GetByID(ctx, *parentID, userID)
	if err != nil {
		return err
	}
	if folder.IsDeleted {
		return model.ErrNotFound
	}
	return nil
}

func (s *FileService) ReserveUpload(ctx context.Context, userID uuid.UUID, size int64, upTo bool) (string, int64, error) {
	key := "objects/" + uuid.NewString()
	reserved, err := s.storageRepo.Reserve(ctx, userID, key, size, upTo)
	return key, reserved, err
}

func (s *FileService) ReserveTeamUpload(ctx context.Context, userID, spaceID uuid.UUID, size int64) (string, int64, error) {
	key := "objects/" + uuid.NewString()
	reserved, err := s.storageRepo.ReserveForSpace(ctx, userID, spaceID, key, size, false)
	return key, reserved, err
}

func (s *FileService) ReleaseUpload(ctx context.Context, key string, attempted bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	pending, err := s.storageRepo.ReleaseUpload(ctx, key, attempted)
	if err == nil && pending && attempted {
		err = s.storageRepo.DeleteDueObject(ctx, key, s.storage.Delete)
	}
	if err != nil {
		log.Print("upload cleanup will be retried")
	}
}

func ValidUploadName(name string) bool {
	return strings.TrimSpace(name) != "" && name != "." && name != ".." &&
		utf8.ValidString(name) && utf8.RuneCountInString(name) <= 255 &&
		!strings.ContainsAny(name, "/\\") && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (s *FileService) storeUpload(ctx context.Context, key, name string, reader io.Reader, size int64) (*model.FileVersion, error) {
	if size < 0 || !ValidUploadName(name) {
		return nil, model.ErrInvalidInput
	}
	if size > s.maxSize {
		return nil, model.ErrFileTooLarge
	}

	prefix := make([]byte, min(int64(512), size))
	if _, err := io.ReadFull(reader, prefix); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, model.ErrInvalidInput
		}
		return nil, fmt.Errorf("read upload prefix: %w", err)
	}
	mimeType := detectMimeType(name, prefix)
	hash := sha256.New()
	content := io.MultiReader(bytes.NewReader(prefix), io.LimitReader(reader, size-int64(len(prefix))))
	if err := s.storage.Upload(ctx, key, io.TeeReader(content, hash), size, mimeType); err != nil {
		return nil, fmt.Errorf("store upload: %w", err)
	}

	return &model.FileVersion{
		ObjectKey: key, Size: size, MimeType: mimeType, SHA256Hash: hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

func (s *FileService) Upload(ctx context.Context, userID uuid.UUID, key, name string, reader io.Reader, size int64, parentID *uuid.UUID) (*FileDTO, error) {
	version, err := s.storeUpload(ctx, key, name, reader, size)
	if err != nil {
		return nil, err
	}
	file := &model.File{
		UserID: userID, Name: name, ObjectKey: key, Size: size,
		MimeType: version.MimeType, SHA256Hash: version.SHA256Hash, ParentFolderID: parentID,
	}
	if err := s.fileRepo.InsertUploaded(ctx, file); err != nil {
		return nil, err
	}
	dto := fileToDTO(file)
	return &dto, nil
}

func (s *FileService) UploadVersion(ctx context.Context, userID, fileID uuid.UUID, key, name string, reader io.Reader, size int64) (*model.FileVersion, error) {
	version, err := s.storeUpload(ctx, key, name, reader, size)
	if err != nil {
		return nil, err
	}
	if err := s.fileRepo.InsertVersion(ctx, userID, fileID, version); err != nil {
		return nil, err
	}
	return version, nil
}

func (s *FileService) ListVersions(ctx context.Context, userID, fileID uuid.UUID, offset, limit int) ([]model.FileVersion, error) {
	return s.fileRepo.ListVersions(ctx, userID, fileID, offset, limit)
}

func (s *FileService) RestoreVersion(ctx context.Context, userID, fileID uuid.UUID, number int) (model.FileVersion, error) {
	return s.fileRepo.RestoreVersion(ctx, userID, fileID, number)
}

func (s *FileService) DownloadVersion(ctx context.Context, userID, fileID uuid.UUID, number int) (io.ReadSeekCloser, string, int64, error) {
	version, name, err := s.fileRepo.Version(ctx, userID, fileID, number)
	if err != nil {
		return nil, "", 0, err
	}
	reader, err := s.storage.Download(ctx, version.ObjectKey)
	if err != nil {
		return nil, "", 0, err
	}
	return reader, name, version.Size, nil
}

type UploadConflictStrategy string

const (
	ConflictError   UploadConflictStrategy = "error"
	ConflictRename  UploadConflictStrategy = "rename"
	ConflictReplace UploadConflictStrategy = "replace"
	ConflictSkip    UploadConflictStrategy = "skip"
)

func ParseUploadConflict(value string) (UploadConflictStrategy, error) {
	switch UploadConflictStrategy(strings.TrimSpace(strings.ToLower(value))) {
	case "", ConflictError:
		return ConflictError, nil
	case ConflictRename:
		return ConflictRename, nil
	case ConflictReplace:
		return ConflictReplace, nil
	case ConflictSkip:
		return ConflictSkip, nil
	default:
		return "", model.ErrInvalidInput
	}
}

// ResolveUploadConflict returns the filename to upload, an existing file for
// replace/skip policies, and any policy error before object storage is touched.
func (s *FileService) ResolveUploadConflict(
	ctx context.Context,
	userID uuid.UUID,
	parentID *uuid.UUID,
	name string,
	strategy UploadConflictStrategy,
) (string, *model.File, error) {
	existing, err := s.fileRepo.GetByNameAndParent(ctx, userID, name, parentID)
	if errors.Is(err, model.ErrNotFound) {
		return name, nil, nil
	}
	if err != nil {
		return "", nil, err
	}

	switch strategy {
	case ConflictError:
		return "", nil, model.ErrConflict
	case ConflictSkip, ConflictReplace:
		return name, existing, nil
	case ConflictRename:
		for attempt := 1; attempt <= 10000; attempt++ {
			candidate := numberedUploadName(name, attempt)
			conflict, err := s.fileRepo.GetByNameAndParent(ctx, userID, candidate, parentID)
			if errors.Is(err, model.ErrNotFound) {
				return candidate, nil, nil
			}
			if err != nil {
				return "", nil, err
			}
			if conflict == nil {
				return candidate, nil, nil
			}
		}
		return "", nil, model.ErrConflict
	default:
		return "", nil, model.ErrInvalidInput
	}
}

func numberedUploadName(name string, number int) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	suffix := fmt.Sprintf(" (%d)", number)
	maxBase := 255 - utf8.RuneCountInString(ext) - utf8.RuneCountInString(suffix)
	runes := []rune(base)
	if maxBase > 0 && len(runes) > maxBase {
		runes = runes[:maxBase]
	}
	return string(runes) + suffix + ext
}
