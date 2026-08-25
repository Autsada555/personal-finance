package identity

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrEmailExists        = errors.New("email is already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidAccess      = errors.New("invalid access token")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
	ErrRefreshReused      = errors.New("refresh token reuse detected")
	ErrUserNotFound       = errors.New("user not found")
)

type User struct {
	ID              uuid.UUID `json:"id"`
	Email           string    `json:"email"`
	PasswordHash    string    `json:"-"`
	DisplayName     string    `json:"display_name"`
	Timezone        string    `json:"timezone"`
	Language        string    `json:"language"`
	DefaultCurrency string    `json:"default_currency"`
	DateFormat      string    `json:"date_format"`
	TokenVersion    int       `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
}

type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	RefreshTokenHash []byte
	TokenFamilyID    uuid.UUID
	UserAgent        string
	IPHash           []byte
	ExpiresAt        time.Time
	CreatedAt        time.Time
}

type SessionInfo struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

type LoginAttempt struct {
	UserID          *uuid.UUID
	EmailNormalized string
	Succeeded       bool
	FailureCode     string
	UserAgent       string
	IPHash          []byte
	OccurredAt      time.Time
}

type AuthResult struct {
	User             User
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}
