package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/storage"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type FileService struct {
	fileRepo    *repository.FileRepository
	folderRepo  *repository.FolderRepository
	storage     storage.FileStorage
	storageRepo *repository.StorageRepository
	maxSize     int64
}

func NewFileService(
	fileRepo *repository.FileRepository,
	folderRepo *repository.FolderRepository,
	minioStorage storage.FileStorage,
	maxUploadSize int64,
	storageRepo *repository.StorageRepository,
) *FileService {
	return &FileService{
		fileRepo:    fileRepo,
		folderRepo:  folderRepo,
		storage:     minioStorage,
		storageRepo: storageRepo,
		maxSize:     maxUploadSize,
	}
}

func (s *FileService) MaxUploadSize() int64 {
	return s.maxSize
}

type FileDTO struct {
	IsFavorite     bool       `json:"is_favorite"`
	ID             uuid.UUID  `json:"id"`
	UserID         uuid.UUID  `json:"user_id"`
	Name           string     `json:"name"`
	Size           int64      `json:"size"`
	MimeType       string     `json:"mime_type"`
	SHA256Hash     string     `json:"sha256_hash"`
	ParentFolderID *uuid.UUID `json:"parent_folder_id"`
	Version        int        `json:"version"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
	DeletedAt      *string    `json:"deleted_at,omitempty"`
	ExpiresAt      *string    `json:"expires_at,omitempty"`
}

func fileToDTO(f *model.File) FileDTO {
	dto := FileDTO{
		IsFavorite:     f.IsFavorite,
		ID:             f.ID,
		UserID:         f.UserID,
		Name:           f.Name,
		Size:           f.Size,
		MimeType:       f.MimeType,
		SHA256Hash:     f.SHA256Hash,
		ParentFolderID: f.ParentFolderID,
		Version:        f.Version,
		CreatedAt:      f.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      f.UpdatedAt.Format(time.RFC3339),
	}
	if f.DeletedAt != nil {
		deletedAt := f.DeletedAt.Format(time.RFC3339)
		dto.DeletedAt = &deletedAt
	}
	return dto
}

func (s *FileService) GetFile(ctx context.Context, fileID uuid.UUID, userID uuid.UUID) (*FileDTO, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID, userID)
	if err != nil {
		return nil, err
	}
	if file.IsDeleted {
		return nil, model.ErrNotFound
	}

	dto := fileToDTO(file)
	return &dto, nil
}

func (s *FileService) Preview(ctx context.Context, fileID uuid.UUID, userID uuid.UUID) (io.ReadSeekCloser, string, int64, string, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID, userID)
	if err != nil {
		return nil, "", 0, "", err
	}
	if file.IsDeleted {
		return nil, "", 0, "", model.ErrNotFound
	}

	reader, err := s.storage.Download(ctx, file.ObjectKey)
	if err != nil {
		return nil, "", 0, "", fmt.Errorf("failed to download from storage: %w", err)
	}

	return reader, file.Name, file.Size, file.MimeType, nil
}

func (s *FileService) Download(ctx context.Context, fileID uuid.UUID, userID uuid.UUID) (io.ReadSeekCloser, string, int64, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID, userID)
	if err != nil {
		return nil, "", 0, err
	}
	if file.IsDeleted {
		return nil, "", 0, model.ErrNotFound
	}

	reader, err := s.storage.Download(ctx, file.ObjectKey)
	if err != nil {
		return nil, "", 0, fmt.Errorf("failed to download from storage: %w", err)
	}

	return reader, file.Name, file.Size, nil
}

func (s *FileService) Delete(ctx context.Context, fileID uuid.UUID, userID uuid.UUID) error {
	file, err := s.fileRepo.GetByID(ctx, fileID, userID)
	if err != nil {
		return err
	}
	if file.IsDeleted {
		return model.ErrNotFound
	}

	return s.fileRepo.SoftDelete(ctx, fileID, userID)
}

func (s *FileService) Update(ctx context.Context, fileID uuid.UUID, userID uuid.UUID, name *string, parentFolderID nullable.UUID) (*FileDTO, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID, userID)
	if err != nil {
		return nil, err
	}
	if file.IsDeleted {
		return nil, model.ErrNotFound
	}

	if name != nil {
		if !ValidUploadName(*name) {
			return nil, model.ErrInvalidInput
		}
		file.Name = *name
	}
	if parentFolderID.Valid {
		file.ParentFolderID = parentFolderID.UUID
	}

	if err := s.fileRepo.Update(ctx, file); err != nil {
		return nil, err
	}

	dto := fileToDTO(file)
	return &dto, nil
}

func (s *FileService) ListMedia(ctx context.Context, userID uuid.UUID, mediaType string, offset, limit int) ([]FileDTO, int, error) {
	files, total, err := s.fileRepo.ListMedia(ctx, userID, mediaType, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]FileDTO, len(files))
	for i, f := range files {
		dtos[i] = fileToDTO(f)
	}
	return dtos, total, nil
}

func (s *FileService) ListFiles(ctx context.Context, userID uuid.UUID, folderID *uuid.UUID, offset, limit int, sort, order string) ([]FileDTO, int, error) {
	files, total, err := s.fileRepo.ListByFolder(ctx, userID, folderID, offset, limit, sort, order)
	if err != nil {
		return nil, 0, err
	}

	dtos := make([]FileDTO, len(files))
	for i, f := range files {
		dtos[i] = fileToDTO(f)
	}

	return dtos, total, nil
}

func detectMimeType(filename string, prefix []byte) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	mimeMap := map[string]string{
		"jpg":  "image/jpeg",
		"jpeg": "image/jpeg",
		"png":  "image/png",
		"gif":  "image/gif",
		"webp": "image/webp",
		"svg":  "image/svg+xml",
		"pdf":  "application/pdf",
		"doc":  "application/msword",
		"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"xls":  "application/vnd.ms-excel",
		"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"zip":  "application/zip",
		"gz":   "application/gzip",
		"tar":  "application/x-tar",
		"mp4":  "video/mp4",
		"mp3":  "audio/mpeg",
		"txt":  "text/plain",
		"html": "text/html",
		"css":  "text/css",
		"js":   "application/javascript",
		"json": "application/json",
		"xml":  "application/xml",
		"csv":  "text/csv",
	}

	extensionMime := mimeMap[ext]
	sniffed := http.DetectContentType(prefix)

	// Office documents are ZIP containers, so the sniffer only sees
	// application/zip. Prefer the (server-side) extension mapping for them.
	switch ext {
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx":
		if extensionMime != "" {
			return extensionMime
		}
	}

	if sniffed != "application/octet-stream" {
		if strings.HasPrefix(sniffed, "text/plain") || strings.HasPrefix(sniffed, "text/xml") {
			if extensionMime != "" {
				return extensionMime
			}
			return "text/plain"
		}
		return sniffed
	}

	if extensionMime != "" {
		return extensionMime
	}
	return "application/octet-stream"
}
