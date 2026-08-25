package identity

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	CreateUserWithSession(context.Context, User, Session) error
	FindUserByEmail(context.Context, string) (User, error)
	CreateSessionWithLogin(context.Context, Session, LoginAttempt) error
	RecordLoginAttempt(context.Context, LoginAttempt) error
	RotateSession(context.Context, []byte, []byte, time.Time, time.Time) (User, Session, error)
	RevokeSession(context.Context, []byte, time.Time, string) error
	RevokeAllSessions(context.Context, uuid.UUID, time.Time, string) error
	GetUser(context.Context, uuid.UUID) (User, error)
	SessionActive(context.Context, uuid.UUID, uuid.UUID, time.Time) (bool, error)
	ChangePassword(context.Context, uuid.UUID, string, time.Time) error
	ListSessions(context.Context, uuid.UUID, time.Time) ([]SessionInfo, error)
	RevokeSessionByID(context.Context, uuid.UUID, uuid.UUID, time.Time, string) error
	DeleteUser(context.Context, uuid.UUID, string, time.Time) error
	CreatePasswordReset(context.Context, string, []byte, time.Time, time.Time) (string, error)
	ConsumePasswordReset(context.Context, []byte, string, time.Time) error
	CreateEmailVerification(context.Context, uuid.UUID, []byte, time.Time, time.Time) (string, error)
	ConsumeEmailVerification(context.Context, []byte, time.Time) error
}

type Service struct {
	repository Repository
	tokens     TokenManager
	now        func() time.Time
	email      EmailSender
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	UserAgent   string
	IPAddress   string
}

type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IPAddress string
}

func NewService(repository Repository, tokens TokenManager) Service {
	return Service{repository: repository, tokens: tokens, now: time.Now, email: DisabledEmailSender{}}
}

func NewServiceWithEmail(repository Repository, tokens TokenManager, email EmailSender) Service {
	if email == nil {
		email = DisabledEmailSender{}
	}
	return Service{repository: repository, tokens: tokens, now: time.Now, email: email}
}

func (s Service) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return AuthResult{}, err
	}
	displayName := strings.TrimSpace(input.DisplayName)
	if len(displayName) < 1 || len(displayName) > 120 {
		return AuthResult{}, errors.New("display name must contain between 1 and 120 characters")
	}
	passwordHash, err := HashPassword(input.Password)
	if err != nil {
		return AuthResult{}, err
	}
	now := s.now().UTC()
	user := User{
		ID:              uuid.New(),
		Email:           email,
		PasswordHash:    passwordHash,
		DisplayName:     displayName,
		Timezone:        "Asia/Bangkok",
		Language:        "th",
		DefaultCurrency: "THB",
		DateFormat:      "DD/MM/YYYY",
		TokenVersion:    1,
		CreatedAt:       now,
	}
	result, session, err := s.prepareSession(user, uuid.New(), uuid.New(), input.UserAgent, input.IPAddress, now)
	if err != nil {
		return AuthResult{}, err
	}
	if err := s.repository.CreateUserWithSession(ctx, user, session); err != nil {
		return AuthResult{}, err
	}
	return result, nil
}

func (s Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	now := s.now().UTC()
	email, err := normalizeEmail(input.Email)
	if err != nil {
		_ = s.repository.RecordLoginAttempt(ctx, newLoginAttempt(input, loginHistoryEmail(input.Email), nil, false, now))
		return AuthResult{}, ErrInvalidCredentials
	}
	user, err := s.repository.FindUserByEmail(ctx, email)
	if err != nil {
		_ = s.repository.RecordLoginAttempt(ctx, newLoginAttempt(input, email, nil, false, now))
		return AuthResult{}, ErrInvalidCredentials
	}
	valid, err := VerifyPassword(user.PasswordHash, input.Password)
	if err != nil || !valid {
		_ = s.repository.RecordLoginAttempt(ctx, newLoginAttempt(input, email, &user.ID, false, now))
		return AuthResult{}, ErrInvalidCredentials
	}
	result, session, err := s.prepareSession(user, uuid.New(), uuid.New(), input.UserAgent, input.IPAddress, now)
	if err != nil {
		return AuthResult{}, err
	}
	if err := s.repository.CreateSessionWithLogin(ctx, session, newLoginAttempt(input, email, &user.ID, true, now)); err != nil {
		return AuthResult{}, err
	}
	return result, nil
}

func newLoginAttempt(input LoginInput, email string, userID *uuid.UUID, succeeded bool, now time.Time) LoginAttempt {
	userAgent := strings.TrimSpace(input.UserAgent)
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	ipDigest := sha256.Sum256([]byte(strings.TrimSpace(input.IPAddress)))
	failureCode := ""
	if !succeeded {
		failureCode = "invalid_credentials"
	}
	return LoginAttempt{
		UserID: userID, EmailNormalized: email, Succeeded: succeeded, FailureCode: failureCode,
		UserAgent: userAgent, IPHash: ipDigest[:], OccurredAt: now,
	}
}

func loginHistoryEmail(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "<invalid>"
	}
	if len(value) > 254 {
		return value[:254]
	}
	return value
}

func (s Service) Refresh(ctx context.Context, rawRefresh string) (AuthResult, error) {
	if len(rawRefresh) < 32 || len(rawRefresh) > 256 {
		return AuthResult{}, ErrInvalidRefresh
	}
	now := s.now().UTC()
	newRaw, newHash, refreshExpiresAt, err := s.tokens.NewRefresh(now)
	if err != nil {
		return AuthResult{}, err
	}
	user, session, err := s.repository.RotateSession(ctx, HashRefresh(rawRefresh), newHash, refreshExpiresAt, now)
	if err != nil {
		return AuthResult{}, err
	}
	access, accessExpiresAt, err := s.tokens.IssueAccess(user, session.ID, now)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		User:             user,
		AccessToken:      access,
		RefreshToken:     newRaw,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
	}, nil
}

func (s Service) Logout(ctx context.Context, rawRefresh string) error {
	if rawRefresh == "" {
		return nil
	}
	return s.repository.RevokeSession(ctx, HashRefresh(rawRefresh), s.now().UTC(), "logout")
}

func (s Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.repository.RevokeAllSessions(ctx, userID, s.now().UTC(), "logout_all")
}

func (s Service) AuthenticateAccess(ctx context.Context, rawAccess string) (User, Session, error) {
	claims, err := s.tokens.ParseAccess(rawAccess)
	if err != nil {
		return User{}, Session{}, ErrInvalidAccess
	}
	userID, _ := uuid.Parse(claims.Subject)
	sessionID, _ := uuid.Parse(claims.SessionID)
	user, err := s.repository.GetUser(ctx, userID)
	if err != nil || user.TokenVersion != claims.TokenVersion {
		return User{}, Session{}, ErrInvalidAccess
	}
	active, err := s.repository.SessionActive(ctx, sessionID, userID, s.now().UTC())
	if err != nil || !active {
		return User{}, Session{}, ErrInvalidAccess
	}
	return user, Session{ID: sessionID, UserID: userID}, nil
}

func (s Service) GetUser(ctx context.Context, userID uuid.UUID) (User, error) {
	return s.repository.GetUser(ctx, userID)
}

func (s Service) ChangePassword(ctx context.Context, userID uuid.UUID, currentPassword, newPassword string) error {
	user, err := s.repository.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	valid, err := VerifyPassword(user.PasswordHash, currentPassword)
	if err != nil || !valid {
		return ErrInvalidCredentials
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repository.ChangePassword(ctx, userID, hash, s.now().UTC())
}
func (s Service) ListSessions(ctx context.Context, userID, currentSessionID uuid.UUID) ([]SessionInfo, error) {
	items, err := s.repository.ListSessions(ctx, userID, s.now().UTC())
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Current = items[index].ID == currentSessionID
	}
	return items, nil
}
func (s Service) RevokeSessionByID(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.repository.RevokeSessionByID(ctx, userID, sessionID, s.now().UTC(), "user_revoked_device")
}
func (s Service) DeleteAccount(ctx context.Context, userID uuid.UUID, password, confirmation string) error {
	if confirmation != "DELETE" {
		return errors.New("account deletion confirmation must exactly equal DELETE")
	}
	user, err := s.repository.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	valid, err := VerifyPassword(user.PasswordHash, password)
	if err != nil || !valid {
		return ErrInvalidCredentials
	}
	random, err := RandomToken(48)
	if err != nil {
		return err
	}
	replacementHash, err := HashPassword(random)
	if err != nil {
		return err
	}
	return s.repository.DeleteUser(ctx, userID, replacementHash, s.now().UTC())
}

func (s Service) ForgotPassword(ctx context.Context, emailRaw string) error {
	email, err := normalizeEmail(emailRaw)
	if err != nil {
		return nil
	}
	raw, err := RandomToken(32)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	recipient, err := s.repository.CreatePasswordReset(ctx, email, HashRefresh(raw), now.Add(30*time.Minute), now)
	if err != nil || recipient == "" {
		return err
	}
	_ = s.email.SendPasswordReset(ctx, recipient, raw)
	return nil
}

func (s Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	if len(rawToken) < 32 || len(rawToken) > 256 {
		return ErrInvalidRefresh
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repository.ConsumePasswordReset(ctx, HashRefresh(rawToken), hash, s.now().UTC())
}

func (s Service) SendEmailVerification(ctx context.Context, userID uuid.UUID) error {
	raw, err := RandomToken(32)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	recipient, err := s.repository.CreateEmailVerification(ctx, userID, HashRefresh(raw), now.Add(24*time.Hour), now)
	if err != nil || recipient == "" {
		return err
	}
	_ = s.email.SendVerification(ctx, recipient, raw)
	return nil
}

func (s Service) VerifyEmail(ctx context.Context, rawToken string) error {
	if len(rawToken) < 32 || len(rawToken) > 256 {
		return ErrInvalidRefresh
	}
	return s.repository.ConsumeEmailVerification(ctx, HashRefresh(rawToken), s.now().UTC())
}

func (s Service) prepareSession(user User, sessionID, familyID uuid.UUID, userAgent, ipAddress string, now time.Time) (AuthResult, Session, error) {
	rawRefresh, refreshHash, refreshExpiresAt, err := s.tokens.NewRefresh(now)
	if err != nil {
		return AuthResult{}, Session{}, err
	}
	access, accessExpiresAt, err := s.tokens.IssueAccess(user, sessionID, now)
	if err != nil {
		return AuthResult{}, Session{}, err
	}
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	ipDigest := sha256.Sum256([]byte(strings.TrimSpace(ipAddress)))
	session := Session{
		ID:               sessionID,
		UserID:           user.ID,
		RefreshTokenHash: refreshHash,
		TokenFamilyID:    familyID,
		UserAgent:        userAgent,
		IPHash:           ipDigest[:],
		ExpiresAt:        refreshExpiresAt,
		CreatedAt:        now,
	}
	return AuthResult{
		User:             user,
		AccessToken:      access,
		RefreshToken:     rawRefresh,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
	}, session, nil
}

func normalizeEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(value)
	if err != nil || strings.ToLower(parsed.Address) != value || len(value) > 254 {
		return "", errors.New("email is invalid")
	}
	return value, nil
}
