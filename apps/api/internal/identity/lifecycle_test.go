package identity

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type lifecycleRepository struct {
	user            User
	passwordChanged bool
	deleted         bool
	sessions        []SessionInfo
	loginAttempts   []LoginAttempt
}

func (r *lifecycleRepository) CreateUserWithSession(context.Context, User, Session) error { return nil }
func (r *lifecycleRepository) FindUserByEmail(context.Context, string) (User, error) {
	return r.user, nil
}
func (r *lifecycleRepository) CreateSessionWithLogin(_ context.Context, _ Session, attempt LoginAttempt) error {
	r.loginAttempts = append(r.loginAttempts, attempt)
	return nil
}
func (r *lifecycleRepository) RecordLoginAttempt(_ context.Context, attempt LoginAttempt) error {
	r.loginAttempts = append(r.loginAttempts, attempt)
	return nil
}
func (r *lifecycleRepository) RotateSession(context.Context, []byte, []byte, time.Time, time.Time) (User, Session, error) {
	return r.user, Session{}, nil
}
func (r *lifecycleRepository) RevokeSession(context.Context, []byte, time.Time, string) error {
	return nil
}
func (r *lifecycleRepository) RevokeAllSessions(context.Context, uuid.UUID, time.Time, string) error {
	return nil
}
func (r *lifecycleRepository) GetUser(_ context.Context, id uuid.UUID) (User, error) {
	if r.user.ID != id {
		return User{}, ErrUserNotFound
	}
	return r.user, nil
}
func (r *lifecycleRepository) SessionActive(context.Context, uuid.UUID, uuid.UUID, time.Time) (bool, error) {
	return true, nil
}
func (r *lifecycleRepository) ChangePassword(_ context.Context, _ uuid.UUID, hash string, _ time.Time) error {
	r.passwordChanged = true
	r.user.PasswordHash = hash
	return nil
}
func (r *lifecycleRepository) ListSessions(context.Context, uuid.UUID, time.Time) ([]SessionInfo, error) {
	return r.sessions, nil
}
func (r *lifecycleRepository) RevokeSessionByID(context.Context, uuid.UUID, uuid.UUID, time.Time, string) error {
	return nil
}
func (r *lifecycleRepository) DeleteUser(context.Context, uuid.UUID, string, time.Time) error {
	r.deleted = true
	return nil
}
func (r *lifecycleRepository) CreatePasswordReset(context.Context, string, []byte, time.Time, time.Time) (string, error) {
	return "", nil
}
func (r *lifecycleRepository) ConsumePasswordReset(context.Context, []byte, string, time.Time) error {
	return nil
}
func (r *lifecycleRepository) CreateEmailVerification(context.Context, uuid.UUID, []byte, time.Time, time.Time) (string, error) {
	return "", nil
}
func (r *lifecycleRepository) ConsumeEmailVerification(context.Context, []byte, time.Time) error {
	return nil
}
func lifecycleService(t *testing.T) (Service, *lifecycleRepository) {
	t.Helper()
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatal(err)
	}
	repository := &lifecycleRepository{user: User{ID: uuid.New(), PasswordHash: hash}, sessions: []SessionInfo{{ID: uuid.New()}, {ID: uuid.New()}}}
	tokens, err := NewTokenManager("a-test-secret-with-more-than-thirty-two-characters", time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(repository, tokens), repository
}
func TestPasswordChangeVerifiesCurrentPassword(t *testing.T) {
	service, repository := lifecycleService(t)
	if err := service.ChangePassword(context.Background(), repository.user.ID, "wrong", "a-new-strong-password-value"); err != ErrInvalidCredentials {
		t.Fatalf("wrong password error=%v", err)
	}
	if repository.passwordChanged {
		t.Fatal("password changed after invalid current password")
	}
	if err := service.ChangePassword(context.Background(), repository.user.ID, "correct-horse-battery-staple", "a-new-strong-password-value"); err != nil {
		t.Fatal(err)
	}
	if !repository.passwordChanged {
		t.Fatal("password was not changed")
	}
}
func TestAccountDeletionRequiresPasswordAndExactConfirmation(t *testing.T) {
	service, repository := lifecycleService(t)
	if err := service.DeleteAccount(context.Background(), repository.user.ID, "correct-horse-battery-staple", "delete"); err == nil {
		t.Fatal("lowercase confirmation accepted")
	}
	if err := service.DeleteAccount(context.Background(), repository.user.ID, "wrong", "DELETE"); err != ErrInvalidCredentials {
		t.Fatalf("wrong password error=%v", err)
	}
	if err := service.DeleteAccount(context.Background(), repository.user.ID, "correct-horse-battery-staple", "DELETE"); err != nil {
		t.Fatal(err)
	}
	if !repository.deleted {
		t.Fatal("account deletion repository was not called")
	}
}
func TestSessionListMarksOnlyCurrentSession(t *testing.T) {
	service, repository := lifecycleService(t)
	items, err := service.ListSessions(context.Background(), repository.user.ID, repository.sessions[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Current || !items[1].Current {
		t.Fatalf("current session flags=%+v", items)
	}
}

func TestLoginRecordsUniformFailedAndSuccessfulAttempts(t *testing.T) {
	service, repository := lifecycleService(t)
	input := LoginInput{Email: "user@example.com", Password: "wrong-password", UserAgent: "test-agent", IPAddress: "192.0.2.1"}
	if _, err := service.Login(context.Background(), input); err != ErrInvalidCredentials {
		t.Fatalf("failed login error=%v", err)
	}
	if len(repository.loginAttempts) != 1 || repository.loginAttempts[0].Succeeded || repository.loginAttempts[0].FailureCode != "invalid_credentials" {
		t.Fatalf("failed attempt=%+v", repository.loginAttempts)
	}
	if string(repository.loginAttempts[0].IPHash) == input.IPAddress {
		t.Fatal("raw IP address was stored")
	}
	input.Password = "correct-horse-battery-staple"
	if _, err := service.Login(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if len(repository.loginAttempts) != 2 || !repository.loginAttempts[1].Succeeded || repository.loginAttempts[1].FailureCode != "" {
		t.Fatalf("successful attempt=%+v", repository.loginAttempts)
	}
}
