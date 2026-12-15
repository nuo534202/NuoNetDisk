package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type TagHandler struct {
	tags *service.TagService
}

func NewTagHandler(tags *service.TagService) *TagHandler {
	return &TagHandler{tags: tags}
}

func (h *TagHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	items, err := h.tags.List(c.Request.Context(), *userID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *TagHandler) Create(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	var input struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	tag, err := h.tags.Create(c.Request.Context(), *userID, input.Name, input.Color)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, tag)
}

func (h *TagHandler) Update(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	tagID, ok := parsePathID(c, "tagId")
	if !ok {
		return
	}
	var input struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	tag, err := h.tags.Update(c.Request.Context(), *userID, tagID, input.Name, input.Color)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, tag)
}

func (h *TagHandler) Delete(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	tagID, ok := parsePathID(c, "tagId")
	if !ok {
		return
	}
	if err := h.tags.Delete(c.Request.Context(), *userID, tagID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TagHandler) FileTags(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, ok := parsePathID(c, "fileId")
	if !ok {
		return
	}
	items, err := h.tags.ListForFile(c.Request.Context(), *userID, fileID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *TagHandler) SetFileTags(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, ok := parsePathID(c, "fileId")
	if !ok {
		return
	}
	tagIDs, ok := bindResourceTags(c)
	if !ok {
		return
	}
	items, err := h.tags.SetForFile(c.Request.Context(), *userID, fileID, tagIDs)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *TagHandler) FolderTags(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	folderID, ok := parsePathID(c, "folderId")
	if !ok {
		return
	}
	items, err := h.tags.ListForFolder(c.Request.Context(), *userID, folderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func (h *TagHandler) SetFolderTags(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	folderID, ok := parsePathID(c, "folderId")
	if !ok {
		return
	}
	tagIDs, ok := bindResourceTags(c)
	if !ok {
		return
	}
	items, err := h.tags.SetForFolder(c.Request.Context(), *userID, folderID, tagIDs)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items})
}

func bindResourceTags(c *gin.Context) ([]uuid.UUID, bool) {
	var input struct {
		TagIDs []string `json:"tag_ids"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return nil, false
	}
	ids := make([]uuid.UUID, 0, len(input.TagIDs))
	for _, value := range input.TagIDs {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			httputil.RespondServiceError(c, model.ErrInvalidInput)
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}
