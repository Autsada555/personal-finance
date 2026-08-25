package identity

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	manager, err := NewTokenManager(strings.Repeat("s", 32), 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user := User{ID: uuid.New(), TokenVersion: 3}
	sessionID := uuid.New()
	raw, expiresAt, err := manager.IssueAccess(user, sessionID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := manager.ParseAccess(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != user.ID.String() || claims.SessionID != sessionID.String() || claims.TokenVersion != 3 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if expiresAt.Before(time.Now().Add(14 * time.Minute)) {
		t.Fatalf("unexpected expiration: %s", expiresAt)
	}
}

func TestAccessTokenRejectsWrongSecret(t *testing.T) {
	first, _ := NewTokenManager(strings.Repeat("a", 32), time.Minute, time.Hour)
	second, _ := NewTokenManager(strings.Repeat("b", 32), time.Minute, time.Hour)
	raw, _, _ := first.IssueAccess(User{ID: uuid.New(), TokenVersion: 1}, uuid.New(), time.Now())
	if _, err := second.ParseAccess(raw); err == nil {
		t.Fatal("ParseAccess() expected signature error")
	}
}

func TestRefreshTokensAreHashedAndUnique(t *testing.T) {
	manager, _ := NewTokenManager(strings.Repeat("s", 32), time.Minute, time.Hour)
	one, oneHash, _, err := manager.NewRefresh(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	two, twoHash, _, err := manager.NewRefresh(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if one == two || string(oneHash) == string(twoHash) || string(oneHash) == one {
		t.Fatal("refresh tokens must be unique and stored as hashes")
	}
}
