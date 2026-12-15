package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

type TagService struct {
	repo *repository.TagRepository
}

func NewTagService(repo *repository.TagRepository) *TagService {
	return &TagService{repo: repo}
}

func normalizeTagName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return "", model.ErrInvalidInput
	}
	return name, nil
}

func normalizeTagColor(color string) (string, error) {
	color = strings.TrimSpace(strings.ToLower(color))
	if color == "" {
		color = "blue"
	}
	allowed := map[string]bool{
		"gray": true, "blue": true, "green": true, "yellow": true,
		"orange": true, "red": true, "purple": true, "pink": true,
	}
	if !allowed[color] {
		return "", model.ErrInvalidInput
	}
	return color, nil
}

func (s *TagService) List(ctx context.Context, userID uuid.UUID) ([]*model.Tag, error) {
	return s.repo.List(ctx, userID)
}

func (s *TagService) Create(ctx context.Context, userID uuid.UUID, name, color string) (*model.Tag, error) {
	name, err := normalizeTagName(name)
	if err != nil {
		return nil, err
	}
	color, err = normalizeTagColor(color)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, userID, name, color)
}

func (s *TagService) Update(ctx context.Context, userID, tagID uuid.UUID, name, color *string) (*model.Tag, error) {
	var normalizedName *string
	if name != nil {
		value, err := normalizeTagName(*name)
		if err != nil {
			return nil, err
		}
		normalizedName = &value
	}
	var normalizedColor *string
	if color != nil {
		value, err := normalizeTagColor(*color)
		if err != nil {
			return nil, err
		}
		normalizedColor = &value
	}
	return s.repo.Update(ctx, userID, tagID, normalizedName, normalizedColor)
}

func (s *TagService) Delete(ctx context.Context, userID, tagID uuid.UUID) error {
	return s.repo.Delete(ctx, userID, tagID)
}

func (s *TagService) ListForFile(ctx context.Context, userID, fileID uuid.UUID) ([]*model.Tag, error) {
	return s.repo.ListForFile(ctx, userID, fileID)
}

func (s *TagService) ListForFolder(ctx context.Context, userID, folderID uuid.UUID) ([]*model.Tag, error) {
	return s.repo.ListForFolder(ctx, userID, folderID)
}

func (s *TagService) SetForFile(ctx context.Context, userID, fileID uuid.UUID, tagIDs []uuid.UUID) ([]*model.Tag, error) {
	tagIDs = uniqueTagIDs(tagIDs)
	if len(tagIDs) > 50 {
		return nil, model.ErrInvalidInput
	}
	if err := s.repo.SetForFile(ctx, userID, fileID, tagIDs); err != nil {
		return nil, err
	}
	return s.repo.ListForFile(ctx, userID, fileID)
}

func (s *TagService) SetForFolder(ctx context.Context, userID, folderID uuid.UUID, tagIDs []uuid.UUID) ([]*model.Tag, error) {
	tagIDs = uniqueTagIDs(tagIDs)
	if len(tagIDs) > 50 {
		return nil, model.ErrInvalidInput
	}
	if err := s.repo.SetForFolder(ctx, userID, folderID, tagIDs); err != nil {
		return nil, err
	}
	return s.repo.ListForFolder(ctx, userID, folderID)
}

func uniqueTagIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	result := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}
