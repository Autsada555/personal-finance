package identity

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

const (
	accessCookie      = "pf_access"
	refreshCookie     = "pf_refresh"
	csrfCookie        = "pf_csrf"
	userContextKey    = "identity_user"
	sessionContextKey = "identity_session"
)

type CookieConfig struct {
	Secure bool
	Domain string
}

type HTTPHandler struct {
	service Service
	cookies CookieConfig
}

func NewHTTPHandler(service Service, cookies CookieConfig) HTTPHandler {
	return HTTPHandler{service: service, cookies: cookies}
}

func RegisterRoutes(v1 *gin.RouterGroup, handler HTTPHandler) {
	auth := v1.Group("/auth")
	auth.POST("/register", handler.Register)
	auth.POST("/login", handler.Login)
	auth.POST("/refresh", handler.CSRF(), handler.Refresh)
	auth.POST("/logout", handler.CSRF(), handler.Logout)
	auth.POST("/forgot-password", handler.ForgotPassword)
	auth.POST("/reset-password", handler.ResetPassword)
	auth.POST("/verify-email", handler.VerifyEmail)

	protectedAuth := v1.Group("/auth")
	protectedAuth.Use(handler.Authenticate(), handler.CSRF())
	protectedAuth.POST("/logout-all", handler.LogoutAll)
	protectedAuth.POST("/change-password", handler.ChangePassword)
	protectedAuth.DELETE("/sessions/:id", handler.RevokeSession)
	protectedAuth.POST("/resend-verification", handler.ResendVerification)

	authRead := v1.Group("/auth")
	authRead.Use(handler.Authenticate())
	authRead.GET("/sessions", handler.Sessions)

	profile := v1.Group("/profile")
	profile.Use(handler.Authenticate())
	profile.GET("", handler.Profile)
	profile.DELETE("", handler.CSRF(), handler.DeleteAccount)
}

func (h HTTPHandler) Register(c *gin.Context) {
	var request struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	result, err := h.service.Register(c.Request.Context(), RegisterInput{
		Email: request.Email, Password: request.Password, DisplayName: request.DisplayName,
		UserAgent: c.Request.UserAgent(), IPAddress: c.ClientIP(),
	})
	if err != nil {
		if errors.Is(err, ErrEmailExists) {
			writeError(c, http.StatusConflict, "EMAIL_ALREADY_REGISTERED", "Email is already registered")
			return
		}
		writeDomainError(c, err)
		return
	}
	if err := h.setSessionCookies(c, result); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create session")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"user": result.User}})
}

func (h HTTPHandler) Login(c *gin.Context) {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	result, err := h.service.Login(c.Request.Context(), LoginInput{
		Email: request.Email, Password: request.Password,
		UserAgent: c.Request.UserAgent(), IPAddress: c.ClientIP(),
	})
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect")
			return
		}
		writeDomainError(c, err)
		return
	}
	if err := h.setSessionCookies(c, result); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create session")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user": result.User}})
}

func (h HTTPHandler) ForgotPassword(c *gin.Context) {
	var request struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.ForgotPassword(c.Request.Context(), request.Email); err != nil {
		writeError(c, http.StatusInternalServerError, "PASSWORD_RESET_UNAVAILABLE", "Unable to request password reset")
		return
	}
	c.Status(http.StatusAccepted)
}

func (h HTTPHandler) ResetPassword(c *gin.Context) {
	var request struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.ResetPassword(c.Request.Context(), request.Token, request.NewPassword); err != nil {
		writeError(c, http.StatusUnprocessableEntity, "PASSWORD_RESET_INVALID", "Reset token is invalid or expired")
		return
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) VerifyEmail(c *gin.Context) {
	var request struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.VerifyEmail(c.Request.Context(), request.Token); err != nil {
		writeError(c, http.StatusUnprocessableEntity, "EMAIL_VERIFICATION_INVALID", "Verification token is invalid or expired")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) ResendVerification(c *gin.Context) {
	user, _ := UserFromContext(c)
	if err := h.service.SendEmailVerification(c.Request.Context(), user.ID); err != nil {
		writeError(c, http.StatusInternalServerError, "EMAIL_VERIFICATION_UNAVAILABLE", "Unable to request email verification")
		return
	}
	c.Status(http.StatusAccepted)
}

func (h HTTPHandler) Refresh(c *gin.Context) {
	raw, err := c.Cookie(refreshCookie)
	if err != nil {
		writeError(c, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Session cannot be refreshed")
		return
	}
	result, err := h.service.Refresh(c.Request.Context(), raw)
	if err != nil {
		h.clearSessionCookies(c)
		writeError(c, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Session cannot be refreshed")
		return
	}
	if err := h.setSessionCookies(c, result); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to refresh session")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user": result.User}})
}

func (h HTTPHandler) Logout(c *gin.Context) {
	raw, _ := c.Cookie(refreshCookie)
	if err := h.service.Logout(c.Request.Context(), raw); err != nil {
		writeError(c, http.StatusInternalServerError, "LOGOUT_FAILED", "Unable to log out")
		return
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) LogoutAll(c *gin.Context) {
	user, ok := UserFromContext(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required")
		return
	}
	if err := h.service.LogoutAll(c.Request.Context(), user.ID); err != nil {
		writeError(c, http.StatusInternalServerError, "LOGOUT_FAILED", "Unable to log out")
		return
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) Profile(c *gin.Context) {
	user, ok := UserFromContext(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user": user}})
}

func (h HTTPHandler) ChangePassword(c *gin.Context) {
	user, _ := UserFromContext(c)
	var request struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), user.ID, request.CurrentPassword, request.NewPassword); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Current password is incorrect")
			return
		}
		writeDomainError(c, err)
		return
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}
func (h HTTPHandler) Sessions(c *gin.Context) {
	user, _ := UserFromContext(c)
	session, _ := SessionFromContext(c)
	items, err := h.service.ListSessions(c.Request.Context(), user.ID, session.ID)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "SESSION_LIST_FAILED", "Unable to load sessions")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"sessions": items}, "meta": gin.H{"count": len(items)}})
}
func (h HTTPHandler) RevokeSession(c *gin.Context) {
	user, _ := UserFromContext(c)
	current, _ := SessionFromContext(c)
	sessionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusNotFound, "SESSION_NOT_FOUND", "Session was not found")
		return
	}
	if err := h.service.RevokeSessionByID(c.Request.Context(), user.ID, sessionID); err != nil {
		writeError(c, http.StatusNotFound, "SESSION_NOT_FOUND", "Session was not found")
		return
	}
	if current.ID == sessionID {
		h.clearSessionCookies(c)
	}
	c.Status(http.StatusNoContent)
}
func (h HTTPHandler) DeleteAccount(c *gin.Context) {
	user, _ := UserFromContext(c)
	var request struct {
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if err := decodeJSON(c, &request); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.DeleteAccount(c.Request.Context(), user.ID, request.Password, request.Confirmation); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Password is incorrect")
			return
		}
		writeDomainError(c, err)
		return
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := ""
		if cookie, err := c.Cookie(accessCookie); err == nil {
			raw = cookie
		} else if header := c.GetHeader("Authorization"); strings.HasPrefix(header, "Bearer ") {
			raw = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		}
		if raw == "" {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required")
			c.Abort()
			return
		}
		user, session, err := h.service.AuthenticateAccess(c.Request.Context(), raw)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Session is invalid or expired")
			c.Abort()
			return
		}
		c.Set(userContextKey, user)
		c.Set(sessionContextKey, session)
		c.Next()
	}
}

func (h HTTPHandler) CSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, err := c.Cookie(csrfCookie)
		header := c.GetHeader("X-CSRF-Token")
		if err != nil || len(cookie) < 32 || len(cookie) != len(header) || subtle.ConstantTimeCompare([]byte(cookie), []byte(header)) != 1 {
			writeError(c, http.StatusForbidden, "CSRF_TOKEN_INVALID", "CSRF token is missing or invalid")
			c.Abort()
			return
		}
		c.Next()
	}
}

func UserFromContext(c *gin.Context) (User, bool) {
	value, exists := c.Get(userContextKey)
	if !exists {
		return User{}, false
	}
	user, ok := value.(User)
	return user, ok
}

func SessionFromContext(c *gin.Context) (Session, bool) {
	value, exists := c.Get(sessionContextKey)
	if !exists {
		return Session{}, false
	}
	session, ok := value.(Session)
	return session, ok
}

func (h HTTPHandler) setSessionCookies(c *gin.Context, result AuthResult) error {
	csrf, err := RandomToken(24)
	if err != nil {
		return err
	}
	h.setCookie(c, accessCookie, result.AccessToken, "/", result.AccessExpiresAt, true)
	h.setCookie(c, refreshCookie, result.RefreshToken, "/api/v1/auth", result.RefreshExpiresAt, true)
	h.setCookie(c, csrfCookie, csrf, "/", result.RefreshExpiresAt, false)
	return nil
}

func (h HTTPHandler) clearSessionCookies(c *gin.Context) {
	past := time.Unix(1, 0)
	h.setCookie(c, accessCookie, "", "/", past, true)
	h.setCookie(c, refreshCookie, "", "/api/v1/auth", past, true)
	h.setCookie(c, csrfCookie, "", "/", past, false)
}

func (h HTTPHandler) setCookie(c *gin.Context, name, value, path string, expires time.Time, httpOnly bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: path, Domain: h.cookies.Domain,
		Expires: expires, MaxAge: int(time.Until(expires).Seconds()),
		Secure: h.cookies.Secure, HttpOnly: httpOnly, SameSite: http.SameSiteLaxMode,
	})
}

func decodeJSON(c *gin.Context, destination any) error {
	return platformhttp.DecodeJSON(c.Writer, c.Request, destination)
}

func writeDomainError(c *gin.Context, err error) {
	if errors.Is(err, ErrInvalidCredentials) {
		writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect")
		return
	}
	writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
}

func writeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}

func parseUserID(c *gin.Context) (uuid.UUID, bool) {
	user, ok := UserFromContext(c)
	return user.ID, ok
}
