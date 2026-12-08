package service

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/google/uuid"

	archiveutil "github.com/nuonuo/nuonetdisk/internal/archive"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/storage"
)

const (
	maxArchiveSelection = 100
	maxArchiveEntries   = 10000
)

type ArchiveEntry struct {
	Name      string
	IsDir     bool
	ObjectKey string
	Size      int64
	ModTime   time.Time
}

type ArchivePlan struct {
	Filename string
	Entries  []ArchiveEntry
}

type archiveFileStore interface {
	ListByIDs(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]*model.File, error)
	ListFilesRecursive(ctx context.Context, userID uuid.UUID, rootIDs []uuid.UUID) ([]repository.FileRecursiveRow, error)
}

type archiveFolderStore interface {
	GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.Folder, error)
	ListByIDs(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]*model.Folder, error)
	ListDescendants(ctx context.Context, userID uuid.UUID, rootIDs []uuid.UUID) ([]repository.FolderDescendant, error)
}

type ArchiveService struct {
	fileRepo   archiveFileStore
	folderRepo archiveFolderStore
	storage    storage.FileStorage
}

func NewArchiveService(
	fileRepo archiveFileStore,
	folderRepo archiveFolderStore,
	fileStorage storage.FileStorage,
) *ArchiveService {
	return &ArchiveService{
		fileRepo:   fileRepo,
		folderRepo: folderRepo,
		storage:    fileStorage,
	}
}

func uniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	result := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func (s *ArchiveService) PlanBatchArchive(ctx context.Context, userID uuid.UUID, fileIDs, folderIDs []uuid.UUID) (*ArchivePlan, error) {
	fileIDs = uniqueUUIDs(fileIDs)
	folderIDs = uniqueUUIDs(folderIDs)
	if len(fileIDs)+len(folderIDs) == 0 || len(fileIDs)+len(folderIDs) > maxArchiveSelection {
		return nil, model.ErrInvalidInput
	}

	files, err := s.fileRepo.ListByIDs(ctx, userID, fileIDs)
	if err != nil {
		return nil, err
	}
	if len(files) != len(fileIDs) {
		return nil, model.ErrNotFound
	}

	folders, err := s.folderRepo.ListByIDs(ctx, userID, folderIDs)
	if err != nil {
		return nil, err
	}
	if len(folders) != len(folderIDs) {
		return nil, model.ErrNotFound
	}

	filename := fmt.Sprintf("nuonetdisk-%s.zip", time.Now().Format("20060102"))
	if len(folders) == 1 && len(files) == 0 {
		filename = archiveutil.ZipFilename(folders[0].Name)
	}

	return s.buildPlan(ctx, userID, files, folders, filename)
}

func (s *ArchiveService) PlanFolderArchive(ctx context.Context, userID uuid.UUID, folderID uuid.UUID) (*ArchivePlan, error) {
	folder, err := s.folderRepo.GetByID(ctx, folderID, userID)
	if err != nil || folder.IsDeleted {
		return nil, model.ErrNotFound
	}
	return s.buildPlan(ctx, userID, nil, []*model.Folder{folder}, archiveutil.ZipFilename(folder.Name))
}

func (s *ArchiveService) buildPlan(
	ctx context.Context,
	userID uuid.UUID,
	files []*model.File,
	folders []*model.Folder,
	filename string,
) (*ArchivePlan, error) {
	plan := &ArchivePlan{Filename: filename}
	usedNames := make(map[string]struct{})
	includedFileIDs := make(map[uuid.UUID]struct{})

	if len(folders) > 0 {
		rootIDs := make([]uuid.UUID, len(folders))
		rootNames := make(map[uuid.UUID]string, len(folders))
		rootNameSet := make(map[string]struct{}, len(folders))
		for i, folder := range folders {
			rootIDs[i] = folder.ID
			rootNames[folder.ID] = archiveutil.UniqueName(rootNameSet, archiveutil.SanitizeSegment(folder.Name))
		}

		descendants, err := s.folderRepo.ListDescendants(ctx, userID, rootIDs)
		if err != nil {
			return nil, err
		}
		for _, descendant := range descendants {
			name := archiveutil.SanitizePath(withRootName(descendant.RelPath, rootNames[descendant.RootID])) + "/"
			name = archiveutil.UniqueName(usedNames, name)
			plan.Entries = append(plan.Entries, ArchiveEntry{
				Name:    name,
				IsDir:   true,
				ModTime: time.Now(),
			})
			if len(plan.Entries) > maxArchiveEntries {
				return nil, model.ErrInvalidInput
			}
		}

		recursiveFiles, err := s.fileRepo.ListFilesRecursive(ctx, userID, rootIDs)
		if err != nil {
			return nil, err
		}
		for _, row := range recursiveFiles {
			folderPath := withRootName(row.FolderPath, rootNames[row.RootID])
			name := archiveutil.SanitizePath(folderPath) + "/" + archiveutil.SanitizeSegment(row.File.Name)
			name = archiveutil.UniqueName(usedNames, name)
			plan.Entries = append(plan.Entries, ArchiveEntry{
				Name:      name,
				ObjectKey: row.File.ObjectKey,
				Size:      row.File.Size,
				ModTime:   row.File.UpdatedAt,
			})
			includedFileIDs[row.File.ID] = struct{}{}
			if len(plan.Entries) > maxArchiveEntries {
				return nil, model.ErrInvalidInput
			}
		}
	}

	for _, file := range files {
		if _, included := includedFileIDs[file.ID]; included {
			continue
		}
		name := archiveutil.UniqueName(usedNames, archiveutil.SanitizeSegment(file.Name))
		plan.Entries = append(plan.Entries, ArchiveEntry{
			Name:      name,
			ObjectKey: file.ObjectKey,
			Size:      file.Size,
			ModTime:   file.UpdatedAt,
		})
		if len(plan.Entries) > maxArchiveEntries {
			return nil, model.ErrInvalidInput
		}
	}

	return plan, nil
}

// withRootName replaces the first path segment (the selected folder's name in
// the repository result) with the deduplicated root name for this archive.
func withRootName(relPath, rootName string) string {
	firstSlash := strings.Index(relPath, "/")
	if firstSlash == -1 {
		return rootName
	}
	return rootName + relPath[firstSlash:]
}

// Write streams the archive to w. Files are copied directly from object storage
// into the ZIP writer; no file content is buffered in memory.
func (s *ArchiveService) Write(ctx context.Context, w io.Writer, plan *ArchivePlan) error {
	zipWriter := zip.NewWriter(w)

	for _, entry := range plan.Entries {
		if entry.IsDir {
			header := &zip.FileHeader{Name: entry.Name, Method: zip.Store, Modified: entry.ModTime}
			header.SetMode(fs.ModeDir | 0o755)
			if _, err := zipWriter.CreateHeader(header); err != nil {
				return err
			}
			continue
		}

		reader, err := s.storage.Download(ctx, entry.ObjectKey)
		if err != nil {
			return fmt.Errorf("failed to open archive entry %q: %w", entry.Name, err)
		}

		header := &zip.FileHeader{Name: entry.Name, Method: zip.Store, Modified: entry.ModTime}
		header.SetMode(0o644)
		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			_ = reader.Close()
			return err
		}

		_, copyErr := io.Copy(writer, reader)
		closeErr := reader.Close()
		if copyErr != nil {
			return fmt.Errorf("failed to stream archive entry %q: %w", entry.Name, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("failed to close archive entry %q: %w", entry.Name, closeErr)
		}
	}

	return zipWriter.Close()
}
