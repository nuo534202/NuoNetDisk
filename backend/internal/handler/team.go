package handler

import (
	"io"
	"mime"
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

type TeamHandler struct {
	teamService *service.TeamService
	activity    *repository.ActivityRepository
}

func NewTeamHandler(teamService *service.TeamService, activity *repository.ActivityRepository) *TeamHandler {
	return &TeamHandler{teamService: teamService, activity: activity}
}

type teamSpaceInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *TeamHandler) CreateSpace(c *gin.Context) {
	actor, ok := actorID(c)
	if !ok {
		return
	}
	var input teamSpaceInput
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.CreateSpace(c.Request.Context(), actor, input.Name, input.Description)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *TeamHandler) ListSpaces(c *gin.Context) {
	actor, ok := actorID(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListSpaces(c.Request.Context(), actor, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) GetSpace(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	result, err := h.teamService.GetSpace(c.Request.Context(), actor, spaceID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) UpdateSpace(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	var input struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.UpdateSpace(c.Request.Context(), actor, spaceID, input.Name, input.Description)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) DeleteSpace(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	if err := h.teamService.DeleteSpace(c.Request.Context(), actor, spaceID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) ListMembers(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListMembers(c.Request.Context(), actor, spaceID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) AddMember(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	var input struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.AddMember(c.Request.Context(), actor, spaceID, input.Email, model.TeamRole(input.Role))
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *TeamHandler) UpdateMember(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	memberID, ok := parsePathID(c, "userId")
	if !ok {
		return
	}
	var input struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.UpdateMember(c.Request.Context(), actor, spaceID, memberID, model.TeamRole(input.Role))
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) RemoveMember(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	memberID, ok := parsePathID(c, "userId")
	if !ok {
		return
	}
	if err := h.teamService.RemoveMember(c.Request.Context(), actor, spaceID, memberID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) Leave(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	if err := h.teamService.RemoveMember(c.Request.Context(), actor, spaceID, actor); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) ListFolders(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	parentID, ok := queryFolderID(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListFolders(c.Request.Context(), actor, spaceID, parentID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) CreateFolder(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	var input struct {
		Name           string        `json:"name"`
		ParentFolderID nullable.UUID `json:"parent_folder_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	var parentID *uuid.UUID
	if input.ParentFolderID.Valid && input.ParentFolderID.UUID != nil {
		parentID = input.ParentFolderID.UUID
	}
	result, err := h.teamService.CreateFolder(c.Request.Context(), actor, spaceID, input.Name, parentID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *TeamHandler) UpdateFolder(c *gin.Context) {
	actor, spaceID, folderID, ok := actorSpaceFolder(c)
	if !ok {
		return
	}
	var input struct {
		Name           *string       `json:"name"`
		ParentFolderID nullable.UUID `json:"parent_folder_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.UpdateFolder(c.Request.Context(), actor, spaceID, folderID, input.Name, input.ParentFolderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) DeleteFolder(c *gin.Context) {
	actor, spaceID, folderID, ok := actorSpaceFolder(c)
	if !ok {
		return
	}
	if err := h.teamService.DeleteFolder(c.Request.Context(), actor, spaceID, folderID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) GetFolderPermissions(c *gin.Context) {
	actor, spaceID, folderID, ok := actorSpaceFolder(c)
	if !ok {
		return
	}
	result, err := h.teamService.GetFolderPermissions(c.Request.Context(), actor, spaceID, folderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) SetFolderPermissions(c *gin.Context) {
	actor, spaceID, folderID, ok := actorSpaceFolder(c)
	if !ok {
		return
	}
	var input service.TeamFolderPermissionsDTO
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.SetFolderPermissions(c.Request.Context(), actor, spaceID, folderID, input.InheritPermissions, input.Members)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) ListFiles(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	parentID, ok := queryFolderID(c, "parent_id")
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListFiles(c.Request.Context(), actor, spaceID, parentID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) UploadFile(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/octet-stream" {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	name := c.Query("name")
	parentID, ok := queryFolderID(c, "parent_id")
	if !ok {
		return
	}
	if parentID == nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	ctx, finish := uploadContext(c)
	defer finish()
	size := c.Request.ContentLength
	if size < 0 {
		httputil.RespondError(c, http.StatusLengthRequired, "LENGTH_REQUIRED", "Upload size must be known before reading the body")
		return
	}
	if size > h.teamService.MaxUploadSize() {
		httputil.RespondServiceError(c, model.ErrFileTooLarge)
		return
	}
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, size)
	result, err := h.teamService.Upload(ctx, actor, spaceID, parentID, name, reader, size)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func (h *TeamHandler) GetFile(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	result, err := h.teamService.GetFile(c.Request.Context(), actor, spaceID, fileID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) UpdateFile(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	var input struct {
		Name           *string       `json:"name"`
		ParentFolderID nullable.UUID `json:"parent_folder_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	result, err := h.teamService.UpdateFile(c.Request.Context(), actor, spaceID, fileID, input.Name, input.ParentFolderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) DeleteFile(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	if err := h.teamService.DeleteFile(c.Request.Context(), actor, spaceID, fileID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) DownloadFile(c *gin.Context) {
	h.openFile(c, false)
}

func (h *TeamHandler) PreviewFile(c *gin.Context) {
	h.openFile(c, true)
}

func (h *TeamHandler) openFile(c *gin.Context, preview bool) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var reader io.ReadSeekCloser
	var name string
	var size int64
	var err error
	if preview {
		var mimeType string
		reader, name, size, mimeType, err = h.teamService.Preview(ctx, actor, spaceID, fileID)
		if err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		if streamFile(c, reader, name, size, mimeType, true) {
			h.activity.Record(ctx, model.DriveActivity{
				UserID: actor, Action: "team_preview", ResourceType: "file",
				ResourceID: &fileID, ResourceName: name,
			})
		}
		return
	}

	reader, name, size, err = h.teamService.Download(ctx, actor, spaceID, fileID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if streamFile(c, reader, name, size, "", false) {
		h.activity.Record(ctx, model.DriveActivity{
			UserID: actor, Action: "team_download", ResourceType: "file",
			ResourceID: &fileID, ResourceName: name,
		})
	}
}

func (h *TeamHandler) ListVersions(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	versions, err := h.teamService.ListVersions(c.Request.Context(), actor, spaceID, fileID, offset, limit+1)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	pageResponse(c, versions, limit)
}

func (h *TeamHandler) UploadVersion(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/octet-stream" {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	ctx, finish := uploadContext(c)
	defer finish()
	size := c.Request.ContentLength
	if size < 0 {
		httputil.RespondError(c, http.StatusLengthRequired, "LENGTH_REQUIRED", "Upload size must be known before reading the body")
		return
	}
	if size > h.teamService.MaxUploadSize() {
		httputil.RespondServiceError(c, model.ErrFileTooLarge)
		return
	}
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, size)
	version, err := h.teamService.UploadVersion(ctx, actor, spaceID, fileID, reader, size)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, version)
}

func (h *TeamHandler) RestoreVersion(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	number, valid := versionNumber(c)
	if !valid {
		return
	}
	version, err := h.teamService.RestoreVersion(c.Request.Context(), actor, spaceID, fileID, number)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, version)
}

func (h *TeamHandler) DownloadVersion(c *gin.Context) {
	actor, spaceID, fileID, ok := actorSpaceFile(c)
	if !ok {
		return
	}
	number, valid := versionNumber(c)
	if !valid {
		return
	}
	reader, name, size, err := h.teamService.DownloadVersion(c.Request.Context(), actor, spaceID, fileID, number)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if streamFile(c, reader, name, size, "", false) {
		h.activity.Record(c.Request.Context(), model.DriveActivity{
			UserID: actor, Action: "team_version_download", ResourceType: "file",
			ResourceID: &fileID, ResourceName: name,
		})
	}
}

func versionNumber(c *gin.Context) (int, bool) {
	n, err := strconv.Atoi(c.Param("version"))
	if err != nil || n < 1 {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return 0, false
	}
	return n, true
}

func actorID(c *gin.Context) (uuid.UUID, bool) {
	userID := getUserID(c)
	if userID == nil {
		return uuid.Nil, false
	}
	return *userID, true
}

func actorAndSpace(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	actor, ok := actorID(c)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	spaceID, ok := parsePathID(c, "spaceId")
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return actor, spaceID, true
}

func actorSpaceFolder(c *gin.Context) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	folderID, ok := parsePathID(c, "folderId")
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return actor, spaceID, folderID, true
}

func actorSpaceFile(c *gin.Context) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	fileID, ok := parsePathID(c, "fileId")
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return actor, spaceID, fileID, true
}

func queryFolderID(c *gin.Context, names ...string) (*uuid.UUID, bool) {
	name := "parent_id"
	if len(names) > 0 {
		name = names[0]
	}
	value := c.Query(name)
	if value == "" {
		return nil, true
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return nil, false
	}
	return &id, true
}

func (h *TeamHandler) Search(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	input, valid := parseSearchInput(c)
	if !valid {
		return
	}
	items, total, err := h.teamService.Search(c.Request.Context(), actor, spaceID, input)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": input.Offset, "limit": input.Limit,
		"has_more": input.Offset+len(items) < total,
	})
}

func (h *TeamHandler) ListMedia(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListMedia(c.Request.Context(), actor, spaceID, c.Query("type"), offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) Storage(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	result, err := h.teamService.Storage(c.Request.Context(), actor, spaceID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) ListDeletedFiles(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListDeletedFiles(c.Request.Context(), actor, spaceID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) ListDeletedFolders(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	items, total, err := h.teamService.ListDeletedFolders(c.Request.Context(), actor, spaceID, offset, limit)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{
		"items": items, "total": total, "offset": offset, "limit": limit,
		"has_more": offset+len(items) < total,
	})
}

func (h *TeamHandler) RestoreFile(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	fileID, ok := parsePathID(c, "fileId")
	if !ok {
		return
	}
	result, err := h.teamService.RestoreFile(c.Request.Context(), actor, spaceID, fileID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) RestoreFolder(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	folderID, ok := parsePathID(c, "folderId")
	if !ok {
		return
	}
	result, err := h.teamService.RestoreFolder(c.Request.Context(), actor, spaceID, folderID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *TeamHandler) PurgeFile(c *gin.Context) {
	h.purge(c, "fileId", model.ResourceTypeFile)
}

func (h *TeamHandler) PurgeFolder(c *gin.Context) {
	h.purge(c, "folderId", model.ResourceTypeFolder)
}

func (h *TeamHandler) purge(c *gin.Context, parameter string, kind model.ResourceType) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	if c.Query("confirm") != "true" {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	id, ok := parsePathID(c, parameter)
	if !ok {
		return
	}
	pending, err := h.teamService.Purge(c.Request.Context(), actor, spaceID, id, kind)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if pending {
		httputil.RespondJSON(c, http.StatusAccepted, gin.H{"pending": true})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TeamHandler) ListShares(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	items, err := h.teamService.ListShares(c.Request.Context(), actor, spaceID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *TeamHandler) CreateShare(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	var req createShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	if req.Permission != string(model.SharePermissionRead) {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	resourceID, err := uuid.Parse(req.ResourceID)
	if err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	var resourceType model.ResourceType
	switch req.ResourceType {
	case string(model.ResourceTypeFile):
		resourceType = model.ResourceTypeFile
	case string(model.ResourceTypeFolder):
		resourceType = model.ResourceTypeFolder
	default:
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	password := ""
	if req.Password != nil {
		password = *req.Password
	}
	result, err := h.teamService.CreateShare(c.Request.Context(), actor, spaceID, service.TeamShareInput{
		ResourceType: resourceType,
		ResourceID:   resourceID,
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

func (h *TeamHandler) RevokeShare(c *gin.Context) {
	actor, spaceID, ok := actorAndSpace(c)
	if !ok {
		return
	}
	shareID, ok := parsePathID(c, "shareId")
	if !ok {
		return
	}
	if err := h.teamService.RevokeShare(c.Request.Context(), actor, spaceID, shareID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
