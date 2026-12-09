package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type ActivityHandler struct {
	activity  *repository.ActivityRepository
	favorites *repository.FavoritesRepository
	folders   *repository.FolderRepository
}

func NewActivityHandler(activity *repository.ActivityRepository, favorites *repository.FavoritesRepository, folders *repository.FolderRepository) *ActivityHandler {
	return &ActivityHandler{activity: activity, favorites: favorites, folders: folders}
}

func (h *ActivityHandler) Favorites(c *gin.Context) {
	h.shortcuts(c, false)
}

func (h *ActivityHandler) Recent(c *gin.Context) {
	h.shortcuts(c, true)
}

func (h *ActivityHandler) shortcuts(c *gin.Context, recent bool) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	list := h.favorites.List
	if recent {
		list = h.favorites.ListRecent
	}
	items, err := list(ctx, *userID, offset, limit+1)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	parents := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		if item.ParentID != nil {
			parents = append(parents, *item.ParentID)
		}
	}
	paths, err := h.folders.GetFolderPaths(ctx, *userID, parents)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	for i, item := range items {
		if item.ParentID != nil {
			items[i].Location = paths[*item.ParentID]
		}
	}
	pageResponse(c, items, limit)
}

func (h *ActivityHandler) AddFavorite(c *gin.Context) {
	h.setFavorite(c, true)
}

func (h *ActivityHandler) RemoveFavorite(c *gin.Context) {
	h.setFavorite(c, false)
}

func (h *ActivityHandler) setFavorite(c *gin.Context, favorite bool) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	id, ok := parsePathID(c, "resourceId")
	if !ok {
		return
	}
	resourceType := model.ResourceType(c.Param("resourceType"))
	if err := h.favorites.Set(c.Request.Context(), *userID, id, resourceType, favorite); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ActivityHandler) List(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	events, err := h.activity.List(c.Request.Context(), *userID, offset, limit+1)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	pageResponse(c, events, limit)
}

func (h *ActivityHandler) AdminList(c *gin.Context) {
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	events, err := h.activity.ListAdmin(c.Request.Context(), offset, limit+1)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	pageResponse(c, events, limit)
}
