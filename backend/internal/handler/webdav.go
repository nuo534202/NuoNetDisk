package handler

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/webdav"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/service"
)

type WebDAVHandler struct {
	authService *service.AuthService
	fileSystem  *service.WebDAVService
	dav         *webdav.Handler
	maxSize     int64
}

func NewWebDAVHandler(
	authService *service.AuthService,
	fileSystem *service.WebDAVService,
	maxSize int64,
) *WebDAVHandler {
	return &WebDAVHandler{
		authService: authService, fileSystem: fileSystem, maxSize: maxSize,
		dav: &webdav.Handler{
			Prefix: "/webdav", FileSystem: fileSystem, LockSystem: webdav.NewMemLS(),
			Logger: func(request *http.Request, err error) {
				if err != nil {
					log.Printf("webdav %s %s: %v", request.Method, request.URL.Path, err)
				}
			},
		},
	}
}

func (h *WebDAVHandler) Handle(c *gin.Context) {
	email, password, ok := c.Request.BasicAuth()
	if !ok {
		h.unauthorized(c)
		return
	}
	user, err := h.authService.AuthenticateWebDAV(c.Request.Context(), email, password)
	if err != nil {
		if errors.Is(err, model.ErrForbidden) {
			c.String(http.StatusForbidden, "WebDAV is available for user accounts only")
			return
		}
		h.unauthorized(c)
		return
	}

	ctx := service.WithWebDAVUser(c.Request.Context(), user.ID)
	request := c.Request
	if request.URL.Path == "/webdav" {
		clone := *request
		clone.URL = request.URL.JoinPath("/")
		request = &clone
	}

	switch request.Method {
	case http.MethodPut:
		if request.ContentLength < 0 {
			c.String(http.StatusLengthRequired, "WebDAV uploads require Content-Length")
			return
		}
		if request.ContentLength > h.maxSize {
			c.String(http.StatusRequestEntityTooLarge, "WebDAV upload exceeds the maximum file size")
			return
		}
		body := service.NewWebDAVBodyReader(
			http.MaxBytesReader(c.Writer, request.Body, request.ContentLength), request.ContentLength,
		)
		request.Body = body
		ctx = service.WithWebDAVUploadSize(ctx, request.ContentLength)
		ctx = service.WithWebDAVBodyState(ctx, body)
	case "COPY":
		source := strings.TrimPrefix(request.URL.Path, "/webdav")
		info, statErr := h.fileSystem.Stat(service.WithWebDAVUser(ctx, user.ID), source)
		if statErr != nil {
			c.String(http.StatusNotFound, "WebDAV source was not found")
			return
		}
		if info.IsDir() {
			c.String(http.StatusForbidden, "Folder COPY is not supported; copy individual files")
			return
		}
		ctx = service.WithWebDAVUploadSize(ctx, info.Size())
	}

	request = request.WithContext(ctx)
	h.dav.ServeHTTP(c.Writer, request)
}

func (h *WebDAVHandler) unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", `Basic realm="NuoNetDisk WebDAV", charset="UTF-8"`)
	c.String(http.StatusUnauthorized, "WebDAV authentication required")
}
