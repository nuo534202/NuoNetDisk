package handler

import (
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type FileHandler struct {
	fileService *service.FileService
	activity    *repository.ActivityRepository
}

func NewFileHandler(fileService *service.FileService, activity *repository.ActivityRepository) *FileHandler {
	return &FileHandler{fileService: fileService, activity: activity}
}

func (h *FileHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	var folderID *uuid.UUID
	if fidStr := c.Query("folder_id"); fidStr != "" {
		fid, err := uuid.Parse(fidStr)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid folder_id")
			return
		}
		folderID = &fid
	}

	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit > 100 {
		limit = 100
	}
	sort := c.DefaultQuery("sort", "name")
	order := c.DefaultQuery("order", "asc")

	files, total, err := h.fileService.ListFiles(c.Request.Context(), *userID, folderID, offset, limit, sort, order)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items":    files,
		"total":    total,
		"offset":   offset,
		"limit":    limit,
		"has_more": offset+len(files) < total,
	})
}

func (h *FileHandler) GetByID(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	fileID, err := uuid.Parse(c.Param("fileId"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid file ID")
		return
	}

	result, err := h.fileService.GetFile(c.Request.Context(), fileID, *userID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *FileHandler) Preview(c *gin.Context) {
	h.open(c, true)
}

func (h *FileHandler) Download(c *gin.Context) {
	h.open(c, false)
}

func (h *FileHandler) open(c *gin.Context, preview bool) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	id, ok := parsePathID(c, "fileId")
	if !ok {
		return
	}
	var reader io.ReadCloser
	var name, mimeType string
	var size int64
	var err error
	action := "download"
	if preview {
		reader, name, size, mimeType, err = h.fileService.Preview(c.Request.Context(), id, *userID)
		action = "preview"
	} else {
		reader, name, size, err = h.fileService.Download(c.Request.Context(), id, *userID)
	}
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if streamFile(c, reader, name, size, mimeType, preview) {
		h.activity.Record(c.Request.Context(), model.DriveActivity{
			UserID: *userID, Action: action, ResourceType: "file", ResourceID: &id, ResourceName: name,
		})
	}
}

func streamFile(c *gin.Context, reader io.ReadCloser, name string, size int64, mimeType string, preview bool) bool {
	defer reader.Close()

	disposition := "attachment"
	if preview {
		disposition = "inline"
		applyPreviewHeaders(c, mimeType)
	} else {
		mimeType = "application/octet-stream"
		c.Header("X-Content-Type-Options", "nosniff")
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", httputil.ContentDisposition(disposition, name))
	c.Header("Content-Length", strconv.FormatInt(size, 10))
	c.Header("Content-Type", mimeType)
	c.Status(http.StatusOK)
	n, err := io.Copy(c.Writer, reader)
	if err == nil && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil && !c.Writer.Written() {
		c.Writer.Header().Del("Content-Length")
		c.Writer.Header().Del("Content-Disposition")
		c.Writer.Header().Del("Content-Type")
		httputil.RespondServiceError(c, err)
	}
	return err == nil
}

func (h *FileHandler) Update(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	fileID, err := uuid.Parse(c.Param("fileId"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid file ID")
		return
	}

	var req struct {
		Name           *string       `json:"name"`
		ParentFolderID nullable.UUID `json:"parent_folder_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid request body")
		return
	}

	result, err := h.fileService.Update(c.Request.Context(), fileID, *userID, req.Name, req.ParentFolderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *FileHandler) Delete(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	fileID, err := uuid.Parse(c.Param("fileId"))
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid file ID")
		return
	}

	if err := h.fileService.Delete(c.Request.Context(), fileID, *userID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func getUserID(c *gin.Context) *uuid.UUID {
	userIDStr := c.GetString("user_id")
	if userIDStr == "" {
		httputil.RespondError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication required")
		return nil
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httputil.RespondError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Invalid user")
		return nil
	}

	return &userID
}
