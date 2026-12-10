package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

type AuthService struct {
	userRepo         *repository.UserRepository
	refreshTokenRepo *repository.RefreshTokenRepository
	jwtService       *auth.JWTService
	refreshSvc       *auth.RefreshTokenService
	accessExpiry     time.Duration
	refreshExpiry    time.Duration
	adminEmail       string
	adminPassword    string
}

func NewAuthService(
	userRepo *repository.UserRepository,
	refreshTokenRepo *repository.RefreshTokenRepository,
	jwtService *auth.JWTService,
	refreshSvc *auth.RefreshTokenService,
	accessExpiry time.Duration,
	refreshExpiry time.Duration,
	adminEmail string,
	adminPassword string,
) *AuthService {
	return &AuthService{
		userRepo:         userRepo,
		refreshTokenRepo: refreshTokenRepo,
		jwtService:       jwtService,
		refreshSvc:       refreshSvc,
		accessExpiry:     accessExpiry,
		refreshExpiry:    refreshExpiry,
		adminEmail:       adminEmail,
		adminPassword:    adminPassword,
	}
}

func (s *AuthService) SeedAdmin(ctx context.Context) error {
	if s.adminEmail == "" || s.adminPassword == "" {
		return nil
	}

	hash, err := auth.HashPassword(s.adminPassword)
	if err != nil {
		return err
	}

	existing, err := s.userRepo.GetByEmail(ctx, s.adminEmail)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return err
	}
	if existing != nil {
		if !existing.IsAdmin {
			if err := s.userRepo.SetAdmin(ctx, existing.ID, true); err != nil {
				return err
			}
		}
		if auth.VerifyPassword(existing.PasswordHash, s.adminPassword) == nil {
			return nil
		}
		return s.refreshTokenRepo.ChangePassword(ctx, existing.ID, existing.PasswordHash, hash)
	}

	user := &model.User{
		Email:        s.adminEmail,
		PasswordHash: hash,
		DisplayName:  "Admin",
		IsAdmin:      true,
	}
	return s.userRepo.Create(ctx, user)
}

type AuthRegisterInput struct {
	Email    string
	Password string
}

type AuthLoginInput struct {
	UserAgent string
	Email     string
	Password  string
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

func (s *AuthService) Register(ctx context.Context, input AuthRegisterInput) (*model.User, error) {
	email := strings.TrimSpace(strings.ToLower(input.Email))
	if email == "" {
		return nil, model.ErrInvalidInput
	}
	if len(input.Password) < 8 || len(input.Password) > 72 {
		return nil, model.ErrInvalidInput
	}

	existing, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, model.ErrDuplicate
	}

	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		return nil, err
	}

	user := &model.User{
		Email:        email,
		PasswordHash: hash,
		DisplayName:  strings.Split(email, "@")[0],
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *AuthService) AuthenticateWebDAV(ctx context.Context, email, password string) (*model.User, error) {
	user, err := s.userRepo.GetByEmail(ctx, strings.TrimSpace(strings.ToLower(email)))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.ErrUnauthenticated
		}
		return nil, err
	}
	if err := auth.VerifyPassword(user.PasswordHash, password); err != nil {
		return nil, model.ErrUnauthenticated
	}
	if user.IsAdmin {
		return nil, model.ErrForbidden
	}
	return user, nil
}

func (s *AuthService) Login(ctx context.Context, input AuthLoginInput) (*TokenPair, *model.User, error) {
	email := strings.TrimSpace(strings.ToLower(input.Email))

	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, nil, model.ErrUnauthenticated
		}
		return nil, nil, err
	}

	if err := auth.VerifyPassword(user.PasswordHash, input.Password); err != nil {
		return nil, nil, model.ErrUnauthenticated
	}

	pair, token, err := s.generateTokenPair(user, uuid.New())
	if err != nil {
		return nil, nil, err
	}
	token.Device = loginDevice(input.UserAgent)
	if err := s.refreshTokenRepo.Insert(ctx, token, user.PasswordHash); err != nil {
		return nil, nil, err
	}

	return pair, user, nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	tokenID, secret, err := s.refreshSvc.ParseRefreshToken(refreshToken)
	if err != nil {
		return nil, model.ErrInvalidInput
	}

	id, err := uuid.Parse(tokenID)
	if err != nil {
		return nil, model.ErrInvalidInput
	}
	stored, err := s.refreshTokenRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if stored.IsRevoked {
		if err := s.refreshTokenRepo.RevokeAllForUser(ctx, stored.UserID); err != nil {
			return nil, err
		}
		return nil, model.ErrTokenRevoked
	}
	if !time.Now().Before(stored.ExpiresAt) {
		return nil, model.ErrTokenExpired
	}
	if err := s.refreshSvc.VerifyRefreshToken(secret, stored.TokenHash); err != nil {
		return nil, model.ErrTokenRevoked
	}

	user, err := s.userRepo.GetByID(ctx, stored.UserID)
	if err != nil {
		return nil, err
	}
	pair, next, err := s.generateTokenPair(user, stored.SessionID)
	if err != nil {
		return nil, err
	}
	if err := s.refreshTokenRepo.Rotate(ctx, stored.ID, next); err != nil {
		return nil, err
	}
	return pair, nil
}

func (s *AuthService) ListSessions(ctx context.Context, userID, currentID uuid.UUID) ([]model.LoginSession, error) {
	return s.refreshTokenRepo.ListSessions(ctx, userID, currentID)
}

func (s *AuthService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.refreshTokenRepo.RevokeSession(ctx, userID, sessionID)
}

func (s *AuthService) RevokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	return s.refreshTokenRepo.RevokeAllForUser(ctx, userID)
}

func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string) error {
	if len(next) < 8 || len(next) > 72 || len(current) > 72 || current == next {
		return model.ErrInvalidInput
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	// The configured super administrator's password is managed by the host.
	if s.adminEmail != "" && strings.EqualFold(user.Email, s.adminEmail) {
		return model.ErrForbidden
	}
	if err := auth.VerifyPassword(user.PasswordHash, current); err != nil {
		return model.ErrIncorrectPassword
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	return s.refreshTokenRepo.ChangePassword(ctx, userID, user.PasswordHash, hash)
}

func (s *AuthService) generateTokenPair(user *model.User, sessionID uuid.UUID) (*TokenPair, *model.RefreshToken, error) {
	accessToken, err := s.jwtService.GenerateSessionAccessToken(user.ID, user.Email, user.IsAdmin, sessionID)
	if err != nil {
		return nil, nil, err
	}
	tokenID, secret, hashedSecret, err := s.refreshSvc.GenerateRefreshToken()
	if err != nil {
		return nil, nil, err
	}
	id, err := uuid.Parse(tokenID)
	if err != nil {
		return nil, nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: tokenID + "." + secret,
		ExpiresIn:    int(s.accessExpiry.Seconds()),
	}, &model.RefreshToken{
		ID:        id,
		UserID:    user.ID,
		SessionID: sessionID,
		TokenHash: hashedSecret,
		ExpiresAt: time.Now().Add(s.refreshExpiry),
	}, nil
}

func loginDevice(userAgent string) string {
	userAgent = strings.ToLower(userAgent)
	browser := "Unknown client"
	switch {
	case strings.Contains(userAgent, "edg/"):
		browser = "Edge"
	case strings.Contains(userAgent, "firefox/") || strings.Contains(userAgent, "fxios/"):
		browser = "Firefox"
	case strings.Contains(userAgent, "chrome/") || strings.Contains(userAgent, "crios/"):
		browser = "Chrome"
	case strings.Contains(userAgent, "safari/"):
		browser = "Safari"
	}
	switch {
	case strings.Contains(userAgent, "iphone") || strings.Contains(userAgent, "ipad"):
		return browser + " on iOS"
	case strings.Contains(userAgent, "android"):
		return browser + " on Android"
	case strings.Contains(userAgent, "windows"):
		return browser + " on Windows"
	case strings.Contains(userAgent, "macintosh"):
		return browser + " on macOS"
	case strings.Contains(userAgent, "linux"):
		return browser + " on Linux"
	default:
		return browser
	}
}
