package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ShareAccessSigner issues and verifies short-lived, stateless access tokens
// for password-protected share links. Tokens are bound to one share link and
// expire after the requested TTL.
type ShareAccessSigner struct {
	secret []byte
}

func NewShareAccessSigner(secret string) *ShareAccessSigner {
	return &ShareAccessSigner{secret: []byte(secret)}
}

func (s *ShareAccessSigner) Sign(linkID uuid.UUID, ttl time.Duration) string {
	expiresAt := time.Now().Add(ttl).Unix()
	payload := linkID.String() + "|" + strconv.FormatInt(expiresAt, 10)
	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	signature := s.sign(encodedPayload)
	return encodedPayload + "." + signature
}

func (s *ShareAccessSigner) Verify(linkID uuid.UUID, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}

	expected := s.sign(parts[0])
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	segments := strings.SplitN(string(payload), "|", 2)
	if len(segments) != 2 || segments[0] != linkID.String() {
		return false
	}

	expiresAt, err := strconv.ParseInt(segments[1], 10, 64)
	if err != nil {
		return false
	}
	return time.Now().Unix() < expiresAt
}

func (s *ShareAccessSigner) sign(payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
