package service

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/storage"
)

type RecycleBinService struct {
	fileRepo   *repository.FileRepository
	folderRepo *repository.FolderRepository
	trash      *repository.RecycleBinRepository
	objects    *repository.StorageRepository
	storage    storage.FileStorage
	retention  time.Duration
}

func NewRecycleBinService(
	fileRepo *repository.FileRepository,
	folderRepo *repository.FolderRepository,
	trash *repository.RecycleBinRepository,
	objects *repository.StorageRepository,
	storage storage.FileStorage,
	retention time.Duration,
) *RecycleBinService {
	return &RecycleBinService{fileRepo: fileRepo, folderRepo: folderRepo, trash: trash,
		objects: objects, storage: storage, retention: retention}
}

func (s *RecycleBinService) ListDeletedFiles(ctx context.Context, userID uuid.UUID, offset, limit int) ([]FileDTO, int, error) {
	files, total, err := s.fileRepo.ListDeleted(ctx, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}

	dtos := make([]FileDTO, len(files))
	for i, f := range files {
		dtos[i] = fileToDTO(f)
		dtos[i].ExpiresAt = s.expiration(f.DeletedAt)
	}

	return dtos, total, nil
}

func (s *RecycleBinService) RestoreFile(ctx context.Context, fileID, userID uuid.UUID) (*FileDTO, error) {
	file, err := s.trash.RestoreFile(ctx, userID, fileID)
	if err != nil {
		return nil, err
	}
	dto := fileToDTO(file)
	return &dto, nil
}

func (s *RecycleBinService) ListDeletedFolders(ctx context.Context, userID uuid.UUID, offset, limit int) ([]FolderDTO, int, error) {
	folders, total, err := s.folderRepo.ListDeleted(ctx, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}

	dtos := make([]FolderDTO, len(folders))
	for i, f := range folders {
		dtos[i] = folderToDTO(f)
		dtos[i].ExpiresAt = s.expiration(f.DeletedAt)
	}

	return dtos, total, nil
}

func (s *RecycleBinService) RestoreFolder(ctx context.Context, folderID, userID uuid.UUID) (*FolderDTO, error) {
	folder, err := s.trash.RestoreFolder(ctx, userID, folderID)
	if err != nil {
		return nil, err
	}
	dto := folderToDTO(folder)
	return &dto, nil
}

func (s *RecycleBinService) Purge(ctx context.Context, userID, id uuid.UUID, kind model.ResourceType) (pending bool, err error) {
	keys, err := s.trash.Purge(ctx, repository.DeletedItem{UserID: userID, ID: id, Type: kind}, nil)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if ctx.Err() != nil {
			return true, nil
		}
		if err := s.objects.DeleteDueObject(ctx, key, s.storage.Delete); err != nil {
			log.Print("object deletion will be retried")
			pending = true
		}
	}
	return pending, nil
}

func (s *RecycleBinService) Expiration(deletedAt *time.Time) *string {
	return s.expiration(deletedAt)
}

func (s *RecycleBinService) expiration(deletedAt *time.Time) *string {
	if deletedAt == nil {
		return nil
	}
	value := deletedAt.Add(s.retention).Format(time.RFC3339)
	return &value
}
