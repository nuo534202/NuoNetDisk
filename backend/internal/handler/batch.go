package handler

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

const maxBatchItems = 100

type BatchHandler struct {
	activity       *repository.ActivityRepository
	fileService    *service.FileService
	folderService  *service.FolderService
	archiveService *service.ArchiveService
}

func NewBatchHandler(
	fileService *service.FileService,
	folderService *service.FolderService,
	archiveService *service.ArchiveService,
	activity *repository.ActivityRepository,
) *BatchHandler {
	return &BatchHandler{
		fileService:    fileService,
		folderService:  folderService,
		archiveService: archiveService,
		activity:       activity,
	}
}

type batchItemRequest struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type batchRequest struct {
	Items               []batchItemRequest `json:"items"`
	DestinationFolderID *uuid.UUID         `json:"destination_folder_id"`
}

type parsedBatchItem struct {
	Type model.ResourceType
	ID   uuid.UUID
}

type batchFailure struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Code string `json:"code"`
}

func parseBatchItems(items []batchItemRequest) ([]parsedBatchItem, error) {
	if len(items) == 0 || len(items) > maxBatchItems {
		return nil, model.ErrInvalidInput
	}

	seen := make(map[string]struct{}, len(items))
	parsed := make([]parsedBatchItem, 0, len(items))
	for _, item := range items {
		var resourceType model.ResourceType
		switch item.Type {
		case "file":
			resourceType = model.ResourceTypeFile
		case "folder":
			resourceType = model.ResourceTypeFolder
		default:
			return nil, model.ErrInvalidInput
		}

		id, err := uuid.Parse(item.ID)
		if err != nil {
			return nil, model.ErrInvalidInput
		}

		key := item.Type + ":" + id.String()
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		parsed = append(parsed, parsedBatchItem{Type: resourceType, ID: id})
	}
	return parsed, nil
}

func failure(item parsedBatchItem, err error) batchFailure {
	_, code := httputil.ServiceErrorStatus(err)
	return batchFailure{Type: string(item.Type), ID: item.ID.String(), Code: code}
}

func (h *BatchHandler) Delete(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	var req batchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid request body")
		return
	}

	items, err := parseBatchItems(req.Items)
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid or empty item list")
		return
	}

	succeeded := 0
	failures := make([]batchFailure, 0)
	for _, item := range items {
		var deleteErr error
		if item.Type == model.ResourceTypeFile {
			deleteErr = h.fileService.Delete(c.Request.Context(), item.ID, *userID)
		} else {
			deleteErr = h.folderService.Delete(c.Request.Context(), item.ID, *userID)
		}
		if deleteErr != nil {
			failures = append(failures, failure(item, deleteErr))
			continue
		}
		succeeded++
	}

	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"succeeded": succeeded,
		"failed":    failures,
	})
}

func (h *BatchHandler) Move(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	var req batchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid request body")
		return
	}

	items, err := parseBatchItems(req.Items)
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid or empty item list")
		return
	}

	var destination nullable.UUID
	if req.DestinationFolderID != nil {
		if _, err := h.folderService.GetByID(c.Request.Context(), *req.DestinationFolderID, *userID); err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		destination = nullable.UUID{Valid: true, UUID: req.DestinationFolderID}
	} else {
		destination = nullable.UUID{Valid: true, UUID: nil}
	}

	succeeded := 0
	failures := make([]batchFailure, 0)
	for _, item := range items {
		var moveErr error
		if item.Type == model.ResourceTypeFile {
			_, moveErr = h.fileService.Update(c.Request.Context(), item.ID, *userID, nil, destination)
		} else {
			_, moveErr = h.folderService.Update(c.Request.Context(), item.ID, *userID, nil, destination)
		}
		if moveErr != nil {
			failures = append(failures, failure(item, moveErr))
			continue
		}
		succeeded++
	}

	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"succeeded": succeeded,
		"failed":    failures,
	})
}

func parseIDList(value string) ([]uuid.UUID, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	ids := make([]uuid.UUID, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := uuid.Parse(part)
		if err != nil {
			return nil, model.ErrInvalidInput
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (h *BatchHandler) Archive(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	fileIDs, err := parseIDList(c.Query("files"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid file ID list")
		return
	}
	folderIDs, err := parseIDList(c.Query("folders"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid folder ID list")
		return
	}

	plan, err := h.archiveService.PlanBatchArchive(c.Request.Context(), *userID, fileIDs, folderIDs)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", httputil.ContentDisposition("attachment", plan.Filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	if err := h.archiveService.Write(c.Request.Context(), c.Writer, plan); err != nil {
		log.Print("failed to stream batch archive")
		return
	}
	h.activity.Record(c.Request.Context(), model.DriveActivity{UserID: *userID, Action: "archive", ResourceType: "selection"})
}
