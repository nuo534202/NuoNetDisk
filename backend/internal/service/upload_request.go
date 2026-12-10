package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type UploadRequestService struct {
	requestRepo *repository.UploadRequestRepository
	folderRepo  *repository.FolderRepository
	activity    *repository.ActivityRepository
	maxFileSize int64
	maxTTL      time.Duration
}

func NewUploadRequestService(
	requestRepo *repository.UploadRequestRepository,
	folderRepo *repository.FolderRepository,
	activity *repository.ActivityRepository,
	maxFileSize int64,
	maxTTL time.Duration,
) *UploadRequestService {
	return &UploadRequestService{
		requestRepo: requestRepo, folderRepo: folderRepo, activity: activity,
		maxFileSize: maxFileSize, maxTTL: maxTTL,
	}
}

type UploadRequestInput struct {
	Title               string
	Description         string
	Password            string
	DestinationFolderID nullable.UUID
	ExpiresAt           *time.Time
	MaxUses             *int
	MaxFileSize         *int64
}

type UploadRequestDTO struct {
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	Description         string  `json:"description"`
	Token               string  `json:"token"`
	DestinationFolderID *string `json:"destination_folder_id"`
	RequiresPassword    bool    `json:"requires_password"`
	ExpiresAt           *string `json:"expires_at"`
	MaxUses             *int    `json:"max_uses"`
	UseCount            int     `json:"use_count"`
	RemainingUses       *int    `json:"remaining_uses"`
	MaxFileSize         int64   `json:"max_file_size"`
	IsRevoked           bool    `json:"is_revoked"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

func (s *UploadRequestService) Create(ctx context.Context, userID uuid.UUID, input UploadRequestInput) (*UploadRequestDTO, error) {
	title := strings.TrimSpace(input.Title)
	description := strings.TrimSpace(input.Description)
	if title == "" || len(title) > 200 || len(description) > 1000 {
		return nil, model.ErrInvalidInput
	}

	var destination *uuid.UUID
	if input.DestinationFolderID.Valid {
		destination = input.DestinationFolderID.UUID
		if destination != nil {
			if *destination == uuid.Nil {
				return nil, model.ErrInvalidInput
			}
			if _, err := s.folderRepo.GetByID(ctx, *destination, userID); err != nil {
				return nil, err
			}
		}
	}

	expiresAt := input.ExpiresAt
	if expiresAt == nil {
		value := time.Now().Add(s.maxTTL)
		expiresAt = &value
	}
	if expiresAt.Before(time.Now().Add(-time.Minute)) || expiresAt.After(time.Now().Add(s.maxTTL)) {
		return nil, model.ErrInvalidInput
	}
	if input.MaxUses != nil && *input.MaxUses <= 0 {
		return nil, model.ErrInvalidInput
	}

	maxFileSize := s.maxFileSize
	if input.MaxFileSize != nil {
		if *input.MaxFileSize <= 0 || *input.MaxFileSize > s.maxFileSize {
			return nil, model.ErrInvalidInput
		}
		maxFileSize = *input.MaxFileSize
	}

	var passwordHash *string
	if strings.TrimSpace(input.Password) != "" {
		if len(input.Password) > 72 {
			return nil, model.ErrInvalidInput
		}
		hash, err := auth.HashPassword(input.Password)
		if err != nil {
			return nil, err
		}
		passwordHash = &hash
	}

	token, err := newRequestToken()
	if err != nil {
		return nil, err
	}
	request := &model.UploadRequest{
		UserID: userID, DestinationFolderID: destination, Title: title, Description: description,
		Token: token, PasswordHash: passwordHash, ExpiresAt: expiresAt, MaxUses: input.MaxUses,
		MaxFileSize: maxFileSize,
	}
	if err := s.requestRepo.Create(ctx, request); err != nil {
		return nil, err
	}

	s.activity.Record(ctx, model.DriveActivity{
		UserID: userID, Action: "request_create", ResourceType: "upload_request",
		ResourceID: &request.ID, ResourceName: request.Title,
	})
	dto := uploadRequestToDTO(request)
	return &dto, nil
}

func (s *UploadRequestService) List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]UploadRequestDTO, int, error) {
	requests, total, err := s.requestRepo.List(ctx, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]UploadRequestDTO, len(requests))
	for i := range requests {
		dtos[i] = uploadRequestToDTO(requests[i])
	}
	return dtos, total, nil
}

func (s *UploadRequestService) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	request, err := s.requestRepo.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.requestRepo.Revoke(ctx, id, userID); err != nil {
		return err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: userID, Action: "request_revoke", ResourceType: "upload_request",
		ResourceID: &id, ResourceName: request.Title,
	})
	return nil
}

func (s *UploadRequestService) Public(ctx context.Context, token string) (*model.UploadRequestPublic, error) {
	request, err := s.requestRepo.GetActiveByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return publicUploadRequest(request), nil
}

func (s *UploadRequestService) BeginUpload(ctx context.Context, token, password string) (*model.UploadRequest, error) {
	request, err := s.requestRepo.GetActiveByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if err := s.VerifyPassword(request, password); err != nil {
		return nil, err
	}
	return s.requestRepo.ReserveUse(ctx, token)
}

func (s *UploadRequestService) ReleaseUse(ctx context.Context, id uuid.UUID) {
	_ = s.requestRepo.ReleaseUse(ctx, id)
}

func (s *UploadRequestService) VerifyPassword(request *model.UploadRequest, password string) error {
	if request.PasswordHash == nil {
		return nil
	}
	if password == "" {
		return model.ErrIncorrectPassword
	}
	if err := auth.VerifyPassword(*request.PasswordHash, password); err != nil {
		return model.ErrIncorrectPassword
	}
	return nil
}

func (s *UploadRequestService) MaxFileSize() int64 {
	return s.maxFileSize
}

func uploadRequestToDTO(request *model.UploadRequest) UploadRequestDTO {
	dto := UploadRequestDTO{
		ID: request.ID.String(), Title: request.Title, Description: request.Description,
		Token: request.Token, RequiresPassword: request.PasswordHash != nil,
		MaxUses: request.MaxUses, UseCount: request.UseCount, MaxFileSize: request.MaxFileSize,
		IsRevoked: request.IsRevoked, CreatedAt: request.CreatedAt.Format(time.RFC3339),
		UpdatedAt: request.UpdatedAt.Format(time.RFC3339),
	}
	if request.DestinationFolderID != nil {
		id := request.DestinationFolderID.String()
		dto.DestinationFolderID = &id
	}
	if request.ExpiresAt != nil {
		value := request.ExpiresAt.Format(time.RFC3339)
		dto.ExpiresAt = &value
	}
	if request.MaxUses != nil {
		remaining := *request.MaxUses - request.UseCount
		dto.RemainingUses = &remaining
	}
	return dto
}

func publicUploadRequest(request *model.UploadRequest) *model.UploadRequestPublic {
	dto := &model.UploadRequestPublic{
		Title: request.Title, Description: request.Description,
		RequiresPassword: request.PasswordHash != nil, ExpiresAt: request.ExpiresAt,
		MaxFileSize: request.MaxFileSize,
	}
	if request.MaxUses != nil {
		remaining := *request.MaxUses - request.UseCount
		dto.RemainingUses = &remaining
	}
	return dto
}

func newRequestToken() (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}
