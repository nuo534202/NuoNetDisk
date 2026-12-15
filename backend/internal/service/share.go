package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/storage"
)

const (
	shareAccessTTL     = time.Hour
	shareContentsLimit = 200
)

type shareLinkStore interface {
	Insert(ctx context.Context, link *model.ShareLink) error
	GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.ShareLink, error)
	GetByToken(ctx context.Context, token string) (*model.ShareLink, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*model.ShareLink, error)
	IncrementDownloadCount(ctx context.Context, id uuid.UUID) error
	Revoke(ctx context.Context, id uuid.UUID, userID uuid.UUID) error
}

type shareFileStore interface {
	GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.File, error)
	ListByFolder(ctx context.Context, userID uuid.UUID, folderID *uuid.UUID, offset, limit int, sort, order string) ([]*model.File, int, error)
}

type shareFolderStore interface {
	GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.Folder, error)
	ListByParent(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID) ([]*model.Folder, error)
	GetAncestors(ctx context.Context, folderID uuid.UUID, userID uuid.UUID) ([]repository.AncestorRow, error)
	IsDescendant(ctx context.Context, folderID, ancestorID uuid.UUID, userID uuid.UUID) (bool, error)
}

type ShareService struct {
	shareRepo  shareLinkStore
	fileRepo   shareFileStore
	folderRepo shareFolderStore
	storage    storage.FileStorage
	signer     *ShareAccessSigner
	maxTTL     time.Duration
}

func NewShareService(
	shareRepo shareLinkStore,
	fileRepo shareFileStore,
	folderRepo shareFolderStore,
	fileStorage storage.FileStorage,
	accessSecret string,
	maxTTL time.Duration,
) *ShareService {
	return &ShareService{
		shareRepo:  shareRepo,
		fileRepo:   fileRepo,
		folderRepo: folderRepo,
		storage:    fileStorage,
		signer:     NewShareAccessSigner(accessSecret),
		maxTTL:     maxTTL,
	}
}

type ShareLinkDTO struct {
	ID                uuid.UUID             `json:"id"`
	UserID            uuid.UUID             `json:"user_id"`
	ResourceType      model.ResourceType    `json:"resource_type"`
	ResourceID        uuid.UUID             `json:"resource_id"`
	ResourceName      string                `json:"resource_name"`
	Token             string                `json:"token"`
	Permission        model.SharePermission `json:"permission"`
	PasswordProtected bool                  `json:"password_protected"`
	MaxDownloads      *int                  `json:"max_downloads"`
	DownloadCount     int                   `json:"download_count"`
	ExpiresAt         *time.Time            `json:"expires_at"`
	IsRevoked         bool                  `json:"is_revoked"`
	IsExpired         bool                  `json:"is_expired"`
	CreatedAt         string                `json:"created_at"`
}

func shareToDTO(l *model.ShareLink, resourceName string) ShareLinkDTO {
	return ShareLinkDTO{
		ID:                l.ID,
		UserID:            l.UserID,
		ResourceType:      l.ResourceType,
		ResourceID:        l.ResourceID,
		ResourceName:      resourceName,
		Token:             l.Token,
		Permission:        l.Permission,
		PasswordProtected: l.PasswordHash != "",
		MaxDownloads:      l.MaxDownloads,
		DownloadCount:     l.DownloadCount,
		ExpiresAt:         l.ExpiresAt,
		IsRevoked:         l.IsRevoked,
		IsExpired:         l.ExpiresAt != nil && time.Now().After(*l.ExpiresAt),
		CreatedAt:         l.CreatedAt.Format(time.RFC3339),
	}
}

type CreateShareInput struct {
	UserID       uuid.UUID
	ResourceType model.ResourceType
	ResourceID   uuid.UUID
	Permission   model.SharePermission
	ExpiresAt    *time.Time
	Password     string
	MaxDownloads *int
}

func (s *ShareService) CreateShareLink(ctx context.Context, input CreateShareInput) (*ShareLinkDTO, error) {
	if input.ResourceType != model.ResourceTypeFile && input.ResourceType != model.ResourceTypeFolder {
		return nil, model.ErrInvalidInput
	}
	if input.Permission != model.SharePermissionRead && input.Permission != model.SharePermissionWrite {
		return nil, model.ErrInvalidInput
	}
	if len(input.Password) > 128 {
		return nil, model.ErrInvalidInput
	}
	if input.MaxDownloads != nil && (*input.MaxDownloads < 1 || *input.MaxDownloads > 100000) {
		return nil, model.ErrInvalidInput
	}

	var resourceName string
	if input.ResourceType == model.ResourceTypeFile {
		file, err := s.fileRepo.GetByID(ctx, input.ResourceID, input.UserID)
		if err != nil {
			return nil, err
		}
		if file.IsDeleted {
			return nil, model.ErrNotFound
		}
		resourceName = file.Name
	} else {
		folder, err := s.folderRepo.GetByID(ctx, input.ResourceID, input.UserID)
		if err != nil {
			return nil, err
		}
		if folder.IsDeleted {
			return nil, model.ErrNotFound
		}
		resourceName = folder.Name
	}

	if input.ExpiresAt != nil {
		if input.ExpiresAt.Before(time.Now()) {
			return nil, model.ErrInvalidInput
		}
		maxExpiry := time.Now().Add(s.maxTTL)
		if input.ExpiresAt.After(maxExpiry) {
			input.ExpiresAt = &maxExpiry
		}
	}

	passwordHash := ""
	if input.Password != "" {
		hash, err := auth.HashPassword(input.Password)
		if err != nil {
			return nil, err
		}
		passwordHash = hash
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)

	link := &model.ShareLink{
		UserID:       input.UserID,
		ResourceType: input.ResourceType,
		ResourceID:   input.ResourceID,
		Token:        token,
		Permission:   input.Permission,
		PasswordHash: passwordHash,
		MaxDownloads: input.MaxDownloads,
		ExpiresAt:    input.ExpiresAt,
	}

	if err := s.shareRepo.Insert(ctx, link); err != nil {
		return nil, err
	}

	dto := shareToDTO(link, resourceName)
	return &dto, nil
}

func (s *ShareService) ListByUser(ctx context.Context, userID uuid.UUID) ([]ShareLinkDTO, error) {
	links, err := s.shareRepo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	dtos := make([]ShareLinkDTO, len(links))
	for i, link := range links {
		dtos[i] = shareToDTO(link, s.resourceName(ctx, link))
	}
	return dtos, nil
}

func (s *ShareService) resourceName(ctx context.Context, link *model.ShareLink) string {
	if link.ResourceType == model.ResourceTypeFile {
		file, err := s.fileRepo.GetByID(ctx, link.ResourceID, link.UserID)
		if err != nil || file.IsDeleted {
			return ""
		}
		return file.Name
	}
	folder, err := s.folderRepo.GetByID(ctx, link.ResourceID, link.UserID)
	if err != nil || folder.IsDeleted {
		return ""
	}
	return folder.Name
}

func (s *ShareService) GetByToken(ctx context.Context, token string) (*model.ShareLink, error) {
	link, err := s.shareRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if link.IsRevoked {
		return nil, model.ErrNotFound
	}

	if link.ExpiresAt != nil && time.Now().After(*link.ExpiresAt) {
		return nil, model.ErrNotFound
	}

	if link.MaxDownloads != nil && link.DownloadCount >= *link.MaxDownloads {
		return nil, model.ErrNotFound
	}

	return link, nil
}

type SharedShareInfo struct {
	Token             string                `json:"token"`
	ResourceType      model.ResourceType    `json:"resource_type"`
	ResourceName      string                `json:"resource_name,omitempty"`
	Permission        model.SharePermission `json:"permission"`
	ExpiresAt         *time.Time            `json:"expires_at,omitempty"`
	PasswordProtected bool                  `json:"password_protected"`
}

// SharedFileDTO and SharedFolderDTO expose only the fields a share recipient
// needs. Internal metadata such as owner IDs, versions, and content hashes is
// deliberately omitted.
type SharedFileDTO struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Size           int64      `json:"size"`
	MimeType       string     `json:"mime_type"`
	ParentFolderID *uuid.UUID `json:"parent_folder_id"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
}

type SharedFolderDTO struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	ParentFolderID *uuid.UUID `json:"parent_folder_id"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
}

func sharedFileToDTO(file *model.File) SharedFileDTO {
	return SharedFileDTO{
		ID:             file.ID,
		Name:           file.Name,
		Size:           file.Size,
		MimeType:       file.MimeType,
		ParentFolderID: file.ParentFolderID,
		CreatedAt:      file.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      file.UpdatedAt.Format(time.RFC3339),
	}
}

func sharedFolderToDTO(folder *model.Folder) SharedFolderDTO {
	return SharedFolderDTO{
		ID:             folder.ID,
		Name:           folder.Name,
		ParentFolderID: folder.ParentFolderID,
		CreatedAt:      folder.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      folder.UpdatedAt.Format(time.RFC3339),
	}
}

type SharedItem struct {
	Type   model.ResourceType `json:"type"`
	File   *SharedFileDTO     `json:"file,omitempty"`
	Folder *SharedFolderDTO   `json:"folder,omitempty"`
}

type SharedResource struct {
	Type        model.ResourceType `json:"type"`
	File        *SharedFileDTO     `json:"file,omitempty"`
	Folder      *SharedFolderDTO   `json:"folder,omitempty"`
	Breadcrumbs []AncestorDTO      `json:"breadcrumbs,omitempty"`
	Items       []SharedItem       `json:"items,omitempty"`
}

type SharedResourceView struct {
	Share            SharedShareInfo `json:"share"`
	RequiresPassword bool            `json:"requires_password"`
	Resource         *SharedResource `json:"resource,omitempty"`
}

func (s *ShareService) GetSharedView(ctx context.Context, token, access string, folderID *uuid.UUID) (*SharedResourceView, error) {
	link, err := s.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	view := &SharedResourceView{
		Share: SharedShareInfo{
			Token:             link.Token,
			ResourceType:      link.ResourceType,
			Permission:        link.Permission,
			ExpiresAt:         link.ExpiresAt,
			PasswordProtected: link.PasswordHash != "",
		},
	}

	if link.PasswordHash != "" && !s.signer.Verify(link.ID, access) {
		view.RequiresPassword = true
		return view, nil
	}

	if link.ResourceType == model.ResourceTypeFile {
		file, err := s.fileRepo.GetByID(ctx, link.ResourceID, link.UserID)
		if err != nil || file.IsDeleted {
			return nil, model.ErrNotFound
		}
		dto := sharedFileToDTO(file)
		view.Share.ResourceName = file.Name
		view.Resource = &SharedResource{Type: model.ResourceTypeFile, File: &dto}
		return view, nil
	}

	root, target, err := s.resolveSharedFolder(ctx, link, folderID)
	if err != nil {
		return nil, err
	}

	files, _, err := s.fileRepo.ListByFolder(ctx, link.UserID, &target.ID, 0, shareContentsLimit, "name", "asc")
	if err != nil {
		return nil, err
	}
	folders, err := s.folderRepo.ListByParent(ctx, link.UserID, &target.ID)
	if err != nil {
		return nil, err
	}

	items := make([]SharedItem, 0, len(folders)+len(files))
	for _, folder := range folders {
		dto := sharedFolderToDTO(folder)
		items = append(items, SharedItem{Type: model.ResourceTypeFolder, Folder: &dto})
	}
	for _, file := range files {
		dto := sharedFileToDTO(file)
		items = append(items, SharedItem{Type: model.ResourceTypeFile, File: &dto})
	}

	breadcrumbs := s.breadcrumbs(ctx, root, target, link.UserID)
	targetDTO := sharedFolderToDTO(target)
	view.Share.ResourceName = root.Name
	view.Resource = &SharedResource{
		Type:        model.ResourceTypeFolder,
		Folder:      &targetDTO,
		Breadcrumbs: breadcrumbs,
		Items:       items,
	}
	return view, nil
}

func (s *ShareService) breadcrumbs(ctx context.Context, root, target *model.Folder, userID uuid.UUID) []AncestorDTO {
	if target.ID == root.ID {
		return []AncestorDTO{{ID: root.ID, Name: root.Name}}
	}

	ancestors, err := s.folderRepo.GetAncestors(ctx, target.ID, userID)
	if err != nil {
		return []AncestorDTO{{ID: target.ID, Name: target.Name}}
	}

	start := -1
	for i, ancestor := range ancestors {
		if ancestor.ID == root.ID {
			start = i
			break
		}
	}
	if start == -1 {
		return []AncestorDTO{{ID: target.ID, Name: target.Name}}
	}

	result := make([]AncestorDTO, 0, len(ancestors)-start)
	for _, ancestor := range ancestors[start:] {
		result = append(result, AncestorDTO{ID: ancestor.ID, Name: ancestor.Name})
	}
	return result
}

func (s *ShareService) Unlock(ctx context.Context, token, password string) (string, int, error) {
	link, err := s.GetByToken(ctx, token)
	if err != nil {
		return "", 0, err
	}
	if link.PasswordHash == "" {
		return "", 0, model.ErrInvalidInput
	}
	if auth.VerifyPassword(link.PasswordHash, password) != nil {
		return "", 0, model.ErrShareLocked
	}

	accessToken := s.signer.Sign(link.ID, shareAccessTTL)
	return accessToken, int(shareAccessTTL.Seconds()), nil
}

func (s *ShareService) authorize(link *model.ShareLink, access string) error {
	if link.PasswordHash != "" && !s.signer.Verify(link.ID, access) {
		return model.ErrShareLocked
	}
	if link.MaxDownloads != nil && link.DownloadCount >= *link.MaxDownloads {
		return model.ErrNotFound
	}
	return nil
}

func (s *ShareService) resolveSharedFile(ctx context.Context, link *model.ShareLink, fileID uuid.UUID) (*model.File, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID, link.UserID)
	if err != nil || file.IsDeleted {
		return nil, model.ErrNotFound
	}

	if link.ResourceType == model.ResourceTypeFile {
		if file.ID != link.ResourceID {
			return nil, model.ErrNotFound
		}
		return file, nil
	}

	parentID := file.ParentFolderID
	if parentID == nil {
		return nil, model.ErrNotFound
	}
	if *parentID == link.ResourceID {
		return file, nil
	}
	inside, err := s.folderRepo.IsDescendant(ctx, *parentID, link.ResourceID, link.UserID)
	if err != nil || !inside {
		return nil, model.ErrNotFound
	}
	return file, nil
}

// OpenSharedFile validates a share link and returns a streaming reader for the
// requested file. When countDownload is true the share's download counter is
// updated atomically, enforcing max_downloads.
func (s *ShareService) OpenSharedFile(ctx context.Context, token string, fileID uuid.UUID, access string, countDownload bool) (io.ReadSeekCloser, *model.File, error) {
	link, err := s.GetByToken(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	if err := s.authorize(link, access); err != nil {
		return nil, nil, err
	}

	file, err := s.resolveSharedFile(ctx, link, fileID)
	if err != nil {
		return nil, nil, err
	}

	reader, err := s.storage.Download(ctx, file.ObjectKey)
	if err != nil {
		return nil, nil, err
	}

	if countDownload {
		if err := s.shareRepo.IncrementDownloadCount(ctx, link.ID); err != nil {
			_ = reader.Close()
			if errors.Is(err, model.ErrNotFound) {
				return nil, nil, model.ErrNotFound
			}
			return nil, nil, err
		}
	}

	return reader, file, nil
}

// GetSharedFolderForArchive validates a folder share and returns the owner and
// requested folder within the shared tree so the caller can build a ZIP archive.
func (s *ShareService) GetSharedFolderForArchive(ctx context.Context, token, access string, folderID *uuid.UUID) (uuid.UUID, uuid.UUID, string, error) {
	link, err := s.GetByToken(ctx, token)
	if err != nil {
		return uuid.Nil, uuid.Nil, "", err
	}
	if err := s.authorize(link, access); err != nil {
		return uuid.Nil, uuid.Nil, "", err
	}
	if link.ResourceType != model.ResourceTypeFolder {
		return uuid.Nil, uuid.Nil, "", model.ErrInvalidInput
	}

	_, folder, err := s.resolveSharedFolder(ctx, link, folderID)
	if err != nil {
		return uuid.Nil, uuid.Nil, "", err
	}

	// A folder archive counts as one download against the share's cap.
	if err := s.shareRepo.IncrementDownloadCount(ctx, link.ID); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return uuid.Nil, uuid.Nil, "", model.ErrNotFound
		}
		return uuid.Nil, uuid.Nil, "", err
	}

	return link.UserID, folder.ID, folder.Name, nil
}

func (s *ShareService) resolveSharedFolder(ctx context.Context, link *model.ShareLink, folderID *uuid.UUID) (*model.Folder, *model.Folder, error) {
	root, err := s.folderRepo.GetByID(ctx, link.ResourceID, link.UserID)
	if err != nil || root.IsDeleted {
		return nil, nil, model.ErrNotFound
	}
	if folderID == nil || *folderID == root.ID {
		return root, root, nil
	}
	target, err := s.folderRepo.GetByID(ctx, *folderID, link.UserID)
	if err != nil || target.IsDeleted {
		return nil, nil, model.ErrNotFound
	}
	inside, err := s.folderRepo.IsDescendant(ctx, target.ID, root.ID, link.UserID)
	if err != nil || !inside {
		return nil, nil, model.ErrNotFound
	}
	return root, target, nil
}

func (s *ShareService) GetOwnedShare(ctx context.Context, shareID, userID uuid.UUID) (*ShareLinkDTO, error) {
	link, err := s.shareRepo.GetByID(ctx, shareID, userID)
	if err != nil {
		return nil, err
	}
	dto := shareToDTO(link, s.resourceName(ctx, link))
	return &dto, nil
}

func (s *ShareService) Revoke(ctx context.Context, shareID uuid.UUID, userID uuid.UUID) error {
	return s.shareRepo.Revoke(ctx, shareID, userID)
}
