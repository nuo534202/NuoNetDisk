package handler

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type StorageHandler struct {
	storage *repository.StorageRepository
}

func NewStorageHandler(storage *repository.StorageRepository) *StorageHandler {
	return &StorageHandler{storage: storage}
}

func (h *StorageHandler) MyUsage(c *gin.Context) {
	if id := getUserID(c); id != nil {
		h.usage(c, *id)
	}
}

func (h *StorageHandler) UserUsage(c *gin.Context) {
	id, ok := parsePathID(c, "userId")
	if ok {
		h.usage(c, id)
	}
}

func (h *StorageHandler) usage(c *gin.Context, id uuid.UUID) {
	usage, err := h.storage.Usage(c.Request.Context(), id)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, usage)
}

func (h *StorageHandler) SetQuota(c *gin.Context) {
	id, ok := parsePathID(c, "userId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req struct {
		Quota json.RawMessage `json:"quota_bytes" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "A storage quota is required")
		return
	}

	var quota *int64
	if !bytes.Equal(req.Quota, []byte("null")) {
		var amount int64
		if err := json.Unmarshal(req.Quota, &amount); err != nil || amount < 0 || amount > 9007199254740991 {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Quota must be a non-negative whole number of bytes or null")
			return
		}
		quota = &amount
	}

	usage, err := h.storage.SetQuota(c.Request.Context(), id, quota)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, usage)
}

func parsePathID(c *gin.Context, parameter string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(parameter))
	if err != nil || id == uuid.Nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid resource ID")
		return uuid.Nil, false
	}
	return id, true
}

func pageParams(c *gin.Context) (offset, limit int, ok bool) {
	var params struct {
		Offset int `form:"offset" binding:"min=0"`
		Limit  int `form:"limit" binding:"min=1,max=100"`
	}
	params.Limit = 20
	if err := c.ShouldBindQuery(&params); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid pagination parameters")
		return 0, 0, false
	}
	return params.Offset, params.Limit, true
}

func pageResponse[T any](c *gin.Context, items []T, limit int) {
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items, "has_more": hasMore})
}

func (h *StorageHandler) Insights(c *gin.Context) {
	id := getUserID(c)
	if id == nil {
		return
	}
	result, err := h.storage.Insights(c.Request.Context(), *id)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}
