package handler

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

const multipartOverhead = 1 << 20
const uploadTimeout = 30 * time.Minute

func reserveUpload(c *gin.Context, ctx context.Context, files *service.FileService, userID uuid.UUID, form bool) (string, int64, bool) {
	size := c.Request.ContentLength
	limit := files.MaxUploadSize()
	if form {
		if size > limit+multipartOverhead {
			httputil.RespondServiceError(c, model.ErrFileTooLarge)
			return "", 0, false
		}
		if size < 0 {
			size = limit
		}
		size = min(size, limit)
	} else if size < 0 {
		httputil.RespondError(c, http.StatusLengthRequired, "LENGTH_REQUIRED", "Upload size must be known before reading the body")
		return "", 0, false
	} else if size > limit {
		httputil.RespondServiceError(c, model.ErrFileTooLarge)
		return "", 0, false
	}
	key, reserved, err := files.ReserveUpload(ctx, userID, size, form)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return "", 0, false
	}
	return key, reserved, true
}

func (h *FileHandler) Upload(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	if contentType != "application/octet-stream" && contentType != "multipart/form-data" {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return
	}
	conflict, err := service.ParseUploadConflict(c.Query("conflict"))
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	ctx, finish := uploadContext(c)
	defer finish()
	var name string
	var parent *uuid.UUID
	if contentType == "application/octet-stream" {
		name = c.Query("name")
		if !service.ValidUploadName(name) {
			httputil.RespondServiceError(c, model.ErrInvalidInput)
			return
		}
		parent, err = parseUploadFolder(c.Query("parent_folder_id"))
		if err == nil {
			err = h.fileService.CheckUploadFolder(ctx, *userID, parent)
		}
		if err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
	}

	key, reserved, ok := reserveUpload(c, ctx, h.fileService, *userID, contentType == "multipart/form-data")
	if !ok {
		return
	}
	attempted := false
	defer func() { h.fileService.ReleaseUpload(ctx, key, attempted) }()
	var reader io.Reader
	var size int64
	if contentType == "multipart/form-data" {
		// The legacy form can put its folder field after the file. Spool only
		// that file to disk so the upload never buffers it in process memory.
		form, err := readUploadForm(c, reserved, h.fileService.MaxUploadSize())
		if err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		defer form.close()
		if err := h.fileService.CheckUploadFolder(ctx, *userID, form.parent); err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		name, parent, size, reader = form.name, form.parent, form.size, form.file
	} else {
		size = c.Request.ContentLength
		reader = http.MaxBytesReader(c.Writer, c.Request.Body, size)
	}
	actualName, existing, err := h.fileService.ResolveUploadConflict(ctx, *userID, parent, name, conflict)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if conflict == service.ConflictSkip && existing != nil {
		if contentType == "application/octet-stream" {
			// Drain the binary body so HTTP clients receive a clean response
			// instead of a connection reset when the request finishes.
			if _, err := io.Copy(io.Discard, reader); err != nil {
				httputil.RespondServiceError(c, model.ErrInvalidInput)
				return
			}
		}
		result, err := h.fileService.GetFile(ctx, existing.ID, *userID)
		if err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		httputil.RespondJSON(c, http.StatusOK, result)
		return
	}
	attempted = true
	if conflict == service.ConflictReplace && existing != nil {
		if _, err := h.fileService.UploadVersion(ctx, *userID, existing.ID, key, existing.Name, reader, size); err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		result, err := h.fileService.GetFile(ctx, existing.ID, *userID)
		if err != nil {
			httputil.RespondServiceError(c, err)
			return
		}
		httputil.RespondJSON(c, http.StatusOK, result)
		return
	}
	result, err := h.fileService.Upload(ctx, *userID, key, actualName, reader, size, parent)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, result)
}

func uploadContext(c *gin.Context) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), uploadTimeout)
	deadline, _ := ctx.Deadline()
	controller := http.NewResponseController(c.Writer)
	_ = controller.SetReadDeadline(deadline)
	return ctx, func() {
		cancel()
		_ = controller.SetReadDeadline(time.Time{})
	}
}

func parseUploadFolder(value string) (*uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return nil, model.ErrInvalidInput
	}
	return &id, nil
}

type uploadForm struct {
	file   *os.File
	name   string
	parent *uuid.UUID
	size   int64
}

func (f *uploadForm) close() {
	if f.file != nil {
		_ = f.file.Close()
		_ = os.Remove(f.file.Name())
	}
}

func readUploadForm(c *gin.Context, reserved, maxSize int64) (*uploadForm, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSize+multipartOverhead)
	reader, err := c.Request.MultipartReader()
	if err != nil {
		return nil, model.ErrInvalidInput
	}
	form := &uploadForm{}
	seenFolder := false
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			form.close()
			return nil, uploadReadError(err)
		}
		switch part.FormName() {
		case "file":
			err = form.readFile(part, reserved)
			if errors.Is(err, model.ErrFileTooLarge) && reserved < maxSize {
				err = model.ErrQuotaExceeded
			}
		case "parent_folder_id":
			if seenFolder {
				err = model.ErrInvalidInput
			} else {
				seenFolder = true
				form.parent, err = readUploadFolder(part)
			}
		default:
			err = model.ErrInvalidInput
		}
		if err != nil {
			form.close()
			return nil, err
		}
		if err := part.Close(); err != nil {
			form.close()
			return nil, uploadReadError(err)
		}
	}
	if form.file == nil {
		return nil, model.ErrInvalidInput
	}
	if _, err := form.file.Seek(0, io.SeekStart); err != nil {
		form.close()
		return nil, err
	}
	return form, nil
}

func (f *uploadForm) readFile(part *multipart.Part, maxSize int64) error {
	_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	if err != nil || f.file != nil || !service.ValidUploadName(params["filename"]) {
		return model.ErrInvalidInput
	}
	f.file, err = os.CreateTemp("", "nuonetdisk-upload-*")
	if err != nil {
		return err
	}
	f.name = params["filename"]
	f.size, err = io.Copy(f.file, io.LimitReader(part, maxSize+1))
	if err != nil {
		var bodyLimit *http.MaxBytesError
		if errors.As(err, &bodyLimit) {
			return model.ErrFileTooLarge
		}
		return err
	}
	if f.size > maxSize {
		return model.ErrFileTooLarge
	}
	return nil
}

func readUploadFolder(part *multipart.Part) (*uuid.UUID, error) {
	var data [65]byte
	n, err := io.ReadFull(part, data[:])
	if err == nil {
		return nil, model.ErrInvalidInput
	}
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, uploadReadError(err)
	}
	return parseUploadFolder(string(data[:n]))
}

func uploadReadError(err error) error {
	var sizeError *http.MaxBytesError
	if errors.As(err, &sizeError) {
		return model.ErrFileTooLarge
	}
	return model.ErrInvalidInput
}

func (h *FileHandler) UploadVersion(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, ok := parsePathID(c, "fileId")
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
	file, err := h.fileService.GetFile(ctx, fileID, *userID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	key, _, ok := reserveUpload(c, ctx, h.fileService, *userID, false)
	if !ok {
		return
	}
	defer h.fileService.ReleaseUpload(ctx, key, true)
	size := c.Request.ContentLength
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, size)
	version, err := h.fileService.UploadVersion(ctx, *userID, fileID, key, file.Name, reader, size)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusCreated, version)
}

func (h *FileHandler) ListVersions(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, ok := parsePathID(c, "fileId")
	if !ok {
		return
	}
	offset, limit, ok := pageParams(c)
	if !ok {
		return
	}
	versions, err := h.fileService.ListVersions(c.Request.Context(), *userID, fileID, offset, limit+1)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	pageResponse(c, versions, limit)
}

func (h *FileHandler) RestoreVersion(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, number, ok := versionParams(c)
	if !ok {
		return
	}
	version, err := h.fileService.RestoreVersion(c.Request.Context(), *userID, fileID, number)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, version)
}

func (h *FileHandler) DownloadVersion(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	fileID, number, ok := versionParams(c)
	if !ok {
		return
	}
	reader, name, size, err := h.fileService.DownloadVersion(c.Request.Context(), *userID, fileID, number)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	if streamFile(c, reader, name, size, "", false) {
		h.activity.Record(c.Request.Context(), model.DriveActivity{
			UserID: *userID, Action: "version_download", ResourceType: "file", ResourceID: &fileID, ResourceName: name,
		})
	}
}

func versionParams(c *gin.Context) (uuid.UUID, int, bool) {
	id, ok := parsePathID(c, "fileId")
	if !ok {
		return uuid.Nil, 0, false
	}
	n, err := strconv.ParseInt(c.Param("version"), 10, 32)
	if err != nil || n < 1 {
		httputil.RespondServiceError(c, model.ErrInvalidInput)
		return uuid.Nil, 0, false
	}
	return id, int(n), true
}
