package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type SearchHandler struct {
	searchService *service.SearchService
}

func NewSearchHandler(searchService *service.SearchService) *SearchHandler {
	return &SearchHandler{searchService: searchService}
}

func parseSearchInput(c *gin.Context) (service.SearchInput, bool) {
	pagination := httputil.ParsePagination(c)
	input := service.SearchInput{
		Query:    c.Query("q"),
		Type:     c.DefaultQuery("type", "all"),
		Category: c.Query("category"),
		Sort:     c.DefaultQuery("sort", "name"),
		Order:    c.DefaultQuery("order", "asc"),
		Offset:   pagination.Offset,
		Limit:    pagination.Limit,
	}

	if value := c.Query("size_min"); value != "" {
		size, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid size_min")
			return input, false
		}
		input.SizeMin = &size
	}
	if value := c.Query("size_max"); value != "" {
		size, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid size_max")
			return input, false
		}
		input.SizeMax = &size
	}
	if value := c.Query("updated_after"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid updated_after")
			return input, false
		}
		input.UpdatedAfter = &parsed
	}
	if value := c.Query("tag_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid tag_id")
			return input, false
		}
		input.TagID = &id
	}
	if value := c.Query("updated_before"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid updated_before")
			return input, false
		}
		input.UpdatedBefore = &parsed
	}
	return input, true
}

func (h *SearchHandler) Search(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	input, ok := parseSearchInput(c)
	if !ok {
		return
	}
	results, total, err := h.searchService.Search(c.Request.Context(), *userID, input)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items":    results,
		"total":    total,
		"offset":   input.Offset,
		"limit":    input.Limit,
		"has_more": input.Offset+len(results) < total,
	})
}
