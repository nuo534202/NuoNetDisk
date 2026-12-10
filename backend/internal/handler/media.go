package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type MediaHandler struct {
	fileService *service.FileService
}

func NewMediaHandler(fileService *service.FileService) *MediaHandler {
	return &MediaHandler{fileService: fileService}
}

func (h *MediaHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.fileService.ListMedia(c.Request.Context(), *userID, c.Query("type"), offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}
