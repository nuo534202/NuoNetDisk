package handler

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type ShareHandler struct {
	activity       *repository.ActivityRepository
	shareService   *service.ShareService
	archiveService *service.ArchiveService
}

func NewShareHandler(shareService *service.ShareService, archiveService *service.ArchiveService, activity *repository.ActivityRepository) *ShareHandler {
	return &ShareHandler{
		shareService:   shareService,
		archiveService: archiveService,
		activity:       activity,
	}
}

type createShareRequest struct {
	ResourceType string     `json:"resource_type" binding:"required"`
	ResourceID   string     `json:"resource_id" binding:"required"`
	Permission   string     `json:"permission" binding:"required"`
	ExpiresAt    *time.Time `json:"expires_at"`
	Password     *string    `json:"password"`
	MaxDownloads *int       `json:"max_downloads"`
}

func (h *ShareHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	links, err := h.shareService.ListByUser(c.Request.Context(), *userID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": links,
		"total": len(links),
	})
}

func (h *ShareHandler) Create(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	var req createShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid request")
		return
	}

	resourceID, err := uuid.Parse(req.ResourceID)
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid resource_id")
		return
	}

	var resourceType model.ResourceType
	switch req.ResourceType {
	case "file":
		resourceType = model.ResourceTypeFile
	case "folder":
		resourceType = model.ResourceTypeFolder
	default:
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "resource_type must be 'file' or 'folder'")
		return
	}

	var permission model.SharePermission
	switch req.Permission {
	case "read":
		permission = model.SharePermissionRead
	case "write":
		permission = model.SharePermissionWrite
	default:
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "permission must be 'read' or 'write'")
		return
	}

	password := ""
	if req.Password != nil {
		password = *req.Password
	}

	result, err := h.shareService.CreateShareLink(c.Request.Context(), service.CreateShareInput{
		UserID:       *userID,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Permission:   permission,
		ExpiresAt:    req.ExpiresAt,
		Password:     password,
		MaxDownloads: req.MaxDownloads,
	})
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *ShareHandler) Revoke(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	shareID, err := uuid.Parse(c.Param("shareId"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid share ID")
		return
	}

	if err := h.shareService.Revoke(c.Request.Context(), shareID, *userID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *ShareHandler) AccessByToken(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		httputil.RespondError(c, http.StatusNotFound, "NOT_FOUND", "Share link not found")
		return
	}

	var folderID *uuid.UUID
	if folderIDStr := c.Query("folder_id"); folderIDStr != "" {
		parsed, err := uuid.Parse(folderIDStr)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid folder_id")
			return
		}
		folderID = &parsed
	}

	view, err := h.shareService.GetSharedView(c.Request.Context(), token, c.Query("access"), folderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, view)
}

type unlockShareRequest struct {
	Password string `json:"password" binding:"required"`
}

func (h *ShareHandler) Unlock(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		httputil.RespondError(c, http.StatusNotFound, "NOT_FOUND", "Share link not found")
		return
	}

	var req unlockShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Password is required")
		return
	}

	accessToken, expiresIn, err := h.shareService.Unlock(c.Request.Context(), token, req.Password)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"access_token": accessToken,
		"expires_in":   expiresIn,
	})
}

func (h *ShareHandler) DownloadFile(c *gin.Context) {
	h.openFile(c, true)
}

func (h *ShareHandler) PreviewFile(c *gin.Context) {
	h.openFile(c, false)
}

func (h *ShareHandler) openFile(c *gin.Context, countDownload bool) {
	token := c.Param("token")
	fileID, err := uuid.Parse(c.Param("fileId"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid file ID")
		return
	}

	reader, file, err := h.shareService.OpenSharedFile(
		c.Request.Context(), token, fileID, c.Query("access"), countDownload,
	)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if streamFile(c, reader, file.Name, file.Size, file.MimeType, !countDownload) {
		action := "preview"
		if countDownload {
			action = "download"
		}
		h.activity.Record(c.Request.Context(), model.DriveActivity{UserID: file.UserID, Action: action, ResourceType: "file", ResourceID: &fileID, ResourceName: file.Name, ViaShare: true})
	}
}

func (h *ShareHandler) ArchiveFolder(c *gin.Context) {
	token := c.Param("token")
	var requestedFolderID *uuid.UUID
	if value := c.Query("folder_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid folder_id")
			return
		}
		requestedFolderID = &id
	}

	userID, folderID, name, err := h.shareService.GetSharedFolderForArchive(c.Request.Context(), token, c.Query("access"), requestedFolderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	plan, err := h.archiveService.PlanFolderArchive(c.Request.Context(), userID, folderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", httputil.ContentDisposition("attachment", plan.Filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	if err := h.archiveService.Write(c.Request.Context(), c.Writer, plan); err != nil {
		log.Print("failed to stream shared archive")
		return
	}
	h.activity.Record(c.Request.Context(), model.DriveActivity{UserID: userID, Action: "archive", ResourceType: "folder", ResourceID: &folderID, ResourceName: name, ViaShare: true})
}
