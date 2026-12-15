package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type SmartFilterHandler struct {
	filters *service.SmartFilterService
}

func NewSmartFilterHandler(filters *service.SmartFilterService) *SmartFilterHandler {
	return &SmartFilterHandler{filters: filters}
}

type smartFilterRequest struct {
	Name              string  `json:"name"`
	Query             string  `json:"q"`
	Type              string  `json:"type"`
	Category          string  `json:"category"`
	SizeMin           *int64  `json:"size_min"`
	SizeMax           *int64  `json:"size_max"`
	UpdatedWithinDays *int    `json:"updated_within_days"`
	Sort              string  `json:"sort"`
	Order             string  `json:"order"`
	TagID             *string `json:"tag_id"`
}

func (r smartFilterRequest) serviceInput() (service.SmartFilterInput, error) {
	input := service.SmartFilterInput{
		Name: r.Name, Query: r.Query, Type: r.Type, Category: r.Category,
		SizeMin: r.SizeMin, SizeMax: r.SizeMax, UpdatedWithinDays: r.UpdatedWithinDays,
		Sort: r.Sort, Order: r.Order,
	}
	if r.TagID != nil {
		id, err := uuid.Parse(*r.TagID)
		if err != nil || id == uuid.Nil {
			return input, model.ErrInvalidInput
		}
		input.TagID = &id
	}
	return input, nil
}

func (h *SmartFilterHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	items, err := h.filters.List(c.Request.Context(), *userID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *SmartFilterHandler) Create(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	var req smartFilterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	input, err := req.serviceInput()
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	filter, err := h.filters.Create(c.Request.Context(), *userID, input)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, filter)
}

func (h *SmartFilterHandler) Update(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	filterID, ok := parsePathID(c, "filterId")
	if !ok {
		return
	}
	var req smartFilterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	input, err := req.serviceInput()
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	filter, err := h.filters.Update(c.Request.Context(), *userID, filterID, input)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, filter)
}

func (h *SmartFilterHandler) Delete(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	filterID, ok := parsePathID(c, "filterId")
	if !ok {
		return
	}
	if err := h.filters.Delete(c.Request.Context(), *userID, filterID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
