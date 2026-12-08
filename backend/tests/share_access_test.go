package tests

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/service"
)

func TestShareAccessSignerRoundTrip(t *testing.T) {
	signer := service.NewShareAccessSigner("a-test-share-access-secret-value")
	linkID := uuid.New()

	token := signer.Sign(linkID, time.Hour)
	if token == "" {
		t.Fatal("Sign returned an empty token")
	}
	if !signer.Verify(linkID, token) {
		t.Fatal("Verify rejected a freshly signed token")
	}
}

func TestShareAccessSignerRejectsWrongLink(t *testing.T) {
	signer := service.NewShareAccessSigner("a-test-share-access-secret-value")
	token := signer.Sign(uuid.New(), time.Hour)

	if signer.Verify(uuid.New(), token) {
		t.Fatal("Verify accepted a token for a different share link")
	}
}

func TestShareAccessSignerRejectsTamperedToken(t *testing.T) {
	signer := service.NewShareAccessSigner("a-test-share-access-secret-value")
	linkID := uuid.New()
	token := signer.Sign(linkID, time.Hour)

	tampered := token[:len(token)-1] + "x"
	if signer.Verify(linkID, tampered) {
		t.Fatal("Verify accepted a tampered token")
	}
	if signer.Verify(linkID, "") {
		t.Fatal("Verify accepted an empty token")
	}
	if signer.Verify(linkID, "not-a-token") {
		t.Fatal("Verify accepted a malformed token")
	}
}

func TestShareAccessSignerRejectsExpiredToken(t *testing.T) {
	signer := service.NewShareAccessSigner("a-test-share-access-secret-value")
	linkID := uuid.New()

	token := signer.Sign(linkID, -time.Minute)
	if signer.Verify(linkID, token) {
		t.Fatal("Verify accepted an expired token")
	}
}

func TestShareAccessSignerRejectsDifferentSecret(t *testing.T) {
	linkID := uuid.New()
	token := service.NewShareAccessSigner("secret-one").Sign(linkID, time.Hour)

	if service.NewShareAccessSigner("secret-two").Verify(linkID, token) {
		t.Fatal("Verify accepted a token signed with a different secret")
	}
}
