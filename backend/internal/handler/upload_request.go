package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type UploadRequestHandler struct {
	requestService *service.UploadRequestService
	fileService    *service.FileService
	activity       *repository.ActivityRepository
}

func NewUploadRequestHandler(
	requestService *service.UploadRequestService,
	fileService *service.FileService,
	activity *repository.ActivityRepository,
) *UploadRequestHandler {
	return &UploadRequestHandler{requestService: requestService, fileService: fileService, activity: activity}
}

type createUploadRequestInput struct {
	Title               string        `json:"title"`
	Description         string        `json:"description"`
	Password            string        `json:"password"`
	DestinationFolderID nullable.UUID `json:"destination_folder_id"`
	ExpiresAt           *string       `json:"expires_at"`
	MaxUses             *int          `json:"max_uses"`
	MaxFileSize         *int64        `json:"max_file_size"`
}

func (h *UploadRequestHandler) Create(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}

	var input createUploadRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	serviceInput := service.UploadRequestInput{
		Title: input.Title, Description: input.Description, Password: input.Password,
		DestinationFolderID: input.DestinationFolderID, MaxUses: input.MaxUses,
		MaxFileSize: input.MaxFileSize,
	}
	if input.ExpiresAt != nil {
		value, err := time.Parse(time.RFC3339, *input.ExpiresAt)
		if err != nil {
			httputil.RespondServiceError(c, model.ErrInvalidInput)
			return
		}
		serviceInput.ExpiresAt = &value
	}

	result, err := h.requestService.Create(c.Request.Context(), *userID, serviceInput)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *UploadRequestHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.requestService.List(c.Request.Context(), *userID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *UploadRequestHandler) Revoke(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	id, ok := parsePathID(c, "requestId")
	if !ok {
		return
	}
	if err := h.requestService.Revoke(c.Request.Context(), id, *userID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *UploadRequestHandler) Public(c *gin.Context) {
	result, err := h.requestService.Public(c.Request.Context(), c.Param("token"))
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *UploadRequestHandler) Upload(c *gin.Context) {
	token := c.Param("token")
	password := c.GetHeader("X-Request-Password")
	name := c.Query("name")
	if !service.ValidUploadName(name) {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	if contentType := c.GetHeader("Content-Type"); contentType != "application/octet-stream" {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}

	ctx, finish := uploadContext(c)
	defer finish()
	request, err := h.requestService.BeginUpload(ctx, token, password)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	limit := min(request.MaxFileSize, h.fileService.MaxUploadSize())
	size := c.Request.ContentLength
	if size < 0 {
		httputil.RespondError(c, http.StatusLengthRequired, "LENGTH_REQUIRED", "Upload size must be known before reading the body")
		h.requestService.ReleaseUse(ctx, request.ID)
		return
	}
	if size > limit {
		httputil.RespondServiceError(c, model.ErrFileTooLarge)
		h.requestService.ReleaseUse(ctx, request.ID)
		return
	}

	key, _, ok := reserveUpload(c, ctx, h.fileService, request.UserID, false)
	if !ok {
		h.requestService.ReleaseUse(ctx, request.ID)
		return
	}
	attempted := false
	defer func() { h.fileService.ReleaseUpload(ctx, key, attempted) }()
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, size)
	attempted = true
	result, err := h.fileService.Upload(ctx, request.UserID, key, name, reader, size, request.DestinationFolderID)
	if err != nil {
		h.requestService.ReleaseUse(ctx, request.ID)
		httputil.RespondServiceError(c, err)
		return
	}

	h.activity.Record(ctx, model.DriveActivity{
		UserID: request.UserID, Action: "request_upload", ResourceType: "upload_request",
		ResourceID: &request.ID, ResourceName: request.Title,
	})
	httputil.RespondJSON(c, http.StatusCreated, result)
}
