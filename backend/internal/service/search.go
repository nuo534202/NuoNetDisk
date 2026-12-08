package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

const maxSearchQueryLength = 200

type SearchService struct {
	searchRepo *repository.SearchRepository
	folderRepo *repository.FolderRepository
}

func NewSearchService(searchRepo *repository.SearchRepository, folderRepo *repository.FolderRepository) *SearchService {
	return &SearchService{searchRepo: searchRepo, folderRepo: folderRepo}
}

type SearchInput struct {
	Query         string
	Type          string
	Category      string
	SizeMin       *int64
	SizeMax       *int64
	UpdatedAfter  *time.Time
	UpdatedBefore *time.Time
	Sort          string
	Order         string
	Offset        int
	Limit         int
}

type SearchResultDTO struct {
	Type           string     `json:"type"`
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Size           *int64     `json:"size"`
	MimeType       string     `json:"mime_type,omitempty"`
	ParentFolderID *uuid.UUID `json:"parent_folder_id"`
	Location       string     `json:"location"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
}

func (s *SearchService) Search(ctx context.Context, userID uuid.UUID, input SearchInput) ([]SearchResultDTO, int, error) {
	query := strings.TrimSpace(input.Query)
	if len(query) > maxSearchQueryLength {
		return nil, 0, model.ErrInvalidInput
	}

	switch input.Type {
	case "":
		input.Type = "all"
	case "all", "file", "folder":
	default:
		return nil, 0, model.ErrInvalidInput
	}

	switch input.Category {
	case "", "image", "video", "audio", "document", "archive", "other":
	default:
		return nil, 0, model.ErrInvalidInput
	}

	switch input.Sort {
	case "":
		input.Sort = "name"
	case "name", "size", "created_at", "updated_at":
	default:
		return nil, 0, model.ErrInvalidInput
	}

	switch input.Order {
	case "":
		input.Order = "asc"
	case "asc", "desc":
	default:
		return nil, 0, model.ErrInvalidInput
	}

	if input.SizeMin != nil && *input.SizeMin < 0 {
		return nil, 0, model.ErrInvalidInput
	}
	if input.SizeMax != nil && *input.SizeMax < 0 {
		return nil, 0, model.ErrInvalidInput
	}
	if input.SizeMin != nil && input.SizeMax != nil && *input.SizeMin > *input.SizeMax {
		return nil, 0, model.ErrInvalidInput
	}
	if input.UpdatedAfter != nil && input.UpdatedBefore != nil && input.UpdatedAfter.After(*input.UpdatedBefore) {
		return nil, 0, model.ErrInvalidInput
	}
	if input.Offset < 0 || input.Limit < 1 || input.Limit > 100 {
		return nil, 0, model.ErrInvalidInput
	}

	hasFilters := input.Type != "all" || input.Category != "" ||
		input.SizeMin != nil || input.SizeMax != nil ||
		input.UpdatedAfter != nil || input.UpdatedBefore != nil
	if query == "" && !hasFilters {
		return []SearchResultDTO{}, 0, nil
	}

	rows, total, err := s.searchRepo.Search(ctx, repository.SearchParams{
		UserID:        userID,
		Query:         query,
		ItemType:      input.Type,
		Category:      input.Category,
		SizeMin:       input.SizeMin,
		SizeMax:       input.SizeMax,
		UpdatedAfter:  input.UpdatedAfter,
		UpdatedBefore: input.UpdatedBefore,
		Sort:          input.Sort,
		Order:         input.Order,
		Offset:        input.Offset,
		Limit:         input.Limit,
	})
	if err != nil {
		return nil, 0, err
	}

	parentIDs := make([]uuid.UUID, 0, len(rows))
	seenParents := make(map[uuid.UUID]struct{})
	for _, row := range rows {
		if row.ParentFolderID == nil {
			continue
		}
		if _, exists := seenParents[*row.ParentFolderID]; exists {
			continue
		}
		seenParents[*row.ParentFolderID] = struct{}{}
		parentIDs = append(parentIDs, *row.ParentFolderID)
	}

	paths, err := s.folderRepo.GetFolderPaths(ctx, userID, parentIDs)
	if err != nil {
		return nil, 0, err
	}

	results := make([]SearchResultDTO, len(rows))
	for i, row := range rows {
		location := "Root"
		if row.ParentFolderID != nil {
			if path, ok := paths[*row.ParentFolderID]; ok && path != "" {
				location = path
			}
		}

		mimeType := ""
		if row.MimeType != nil {
			mimeType = *row.MimeType
		}

		results[i] = SearchResultDTO{
			Type:           row.ItemType,
			ID:             row.ID,
			Name:           row.Name,
			Size:           row.Size,
			MimeType:       mimeType,
			ParentFolderID: row.ParentFolderID,
			Location:       location,
			CreatedAt:      row.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      row.UpdatedAt.Format(time.RFC3339),
		}
	}

	return results, total, nil
}
