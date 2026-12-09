package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

type AuthHandler struct {
	authService *service.AuthService
}

func NewAuthHandler(authService *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

type registerRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid email or password")
		return
	}

	user, err := h.authService.Register(c.Request.Context(), service.AuthRegisterInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusCreated, gin.H{
		"id":           user.ID,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"avatar_url":   user.AvatarURL,
		"bio":          user.Bio,
		"gender":       user.Gender,
		"created_at":   user.CreatedAt.Format(time.RFC3339),
		"updated_at":   user.UpdatedAt.Format(time.RFC3339),
	})
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid email or password")
		return
	}

	pair, _, err := h.authService.Login(c.Request.Context(), service.AuthLoginInput{
		UserAgent: c.Request.UserAgent(),
		Email:     req.Email,
		Password:  req.Password,
	})
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, pair)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid refresh token")
		return
	}

	pair, err := h.authService.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}

	httputil.RespondJSON(c, http.StatusOK, pair)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	h.revokeSession(c, c.GetString("session_id"))
}

func (h *AuthHandler) Sessions(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	currentID, _ := uuid.Parse(c.GetString("session_id"))
	result, err := h.authService.ListSessions(c.Request.Context(), *userID, currentID)
	if err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	httputil.RespondJSON(c, http.StatusOK, result)
}

func (h *AuthHandler) RevokeSession(c *gin.Context) {
	h.revokeSession(c, c.Param("sessionId"))
}

func (h *AuthHandler) revokeSession(c *gin.Context, id string) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	sessionID, err := uuid.Parse(id)
	if err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Invalid session ID")
		return
	}
	if err := h.authService.RevokeSession(c.Request.Context(), *userID, sessionID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) RevokeAllSessions(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	if err := h.authService.RevokeAllSessions(c.Request.Context(), *userID); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID := getUserID(c)
	if userID == nil {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req struct {
		Current string `json:"current_password" binding:"required"`
		New     string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.RespondError(c, http.StatusBadRequest, "INVALID_INPUT", "Current and new passwords are required")
		return
	}
	if err := h.authService.ChangePassword(c.Request.Context(), *userID, req.Current, req.New); err != nil {
		httputil.RespondServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
