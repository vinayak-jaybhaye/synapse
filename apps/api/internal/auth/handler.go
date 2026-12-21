package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/config"
	apierrors "github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/limits"
	"github.com/synapse/httpauth"
	"github.com/synapse/ratelimit"
)

type AuthHandler struct {
	svc     AuthService
	sessSvc SessionService
	cfg     *config.Config
	limiter ratelimit.Limiter
}

func NewAuthHandler(svc AuthService, sessSvc SessionService, cfg *config.Config, limiter ratelimit.Limiter) *AuthHandler {
	return &AuthHandler{
		svc:     svc,
		sessSvc: sessSvc,
		cfg:     cfg,
		limiter: limiter,
	}
}

// Browser login and registration require a non-simple request from a trusted
// origin (enforced by CORS middleware). JSON-only native clients can still use
// bearer authentication without browser cookies.
func authRequestMode(c *gin.Context) (cookieMode bool, ok bool) {
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "application/json required"})
		return false, false
	}
	mode := c.GetHeader(httpauth.SessionModeHeader)
	if mode != "" && mode != httpauth.CookieMode {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session mode"})
		return false, false
	}
	if (c.GetHeader("Origin") != "" || c.GetHeader("Sec-Fetch-Site") != "") && mode != httpauth.CookieMode {
		c.JSON(http.StatusForbidden, gin.H{"error": "browser session mode required"})
		return false, false
	}
	c.Header("Cache-Control", "no-store")
	return mode == httpauth.CookieMode, true
}

// The existing cookie is proof of the specific session being replaced.
// A native bearer login does not change browser cookies.
func (h *AuthHandler) replacedCookie(c *gin.Context, cookieMode bool) string {
	if !cookieMode {
		return ""
	}
	token, _ := c.Cookie(h.cfg.SessionCookieName)
	return token
}

func (h *AuthHandler) finishAuthentication(c *gin.Context, status int, resp *AuthResponse, rawToken string, cookieMode bool) {
	if cookieMode {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(h.cfg.SessionCookieName, rawToken, int(h.cfg.SessionTTL.Seconds()), "/", "", h.cfg.SessionCookieSecure, true)
		resp.Token = ""
	}
	c.JSON(status, resp)
}

// @Summary Register
// @Description Register a new user account with session cookies
// @Tags auth
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Registration Info"
// @Success 201 {object} AuthResponse
// @Failure 400 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	cookieMode, ok := authRequestMode(c)
	if !ok {
		return
	}
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if len(req.Password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password exceeds 72 bytes"})
		return
	}
	if !limits.Check(c, h.limiter, "register-account", strings.ToLower(strings.TrimSpace(req.Email)), limits.RegisterAccount, false) {
		return
	}

	ipAddress := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")

	resp, rawToken, err := h.sessSvc.Register(c.Request.Context(), &req, ipAddress, userAgent, h.replacedCookie(c, cookieMode))
	if err != nil {
		if errors.Is(err, ErrUserExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "user with this email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to register user"})
		return
	}

	h.finishAuthentication(c, http.StatusCreated, resp, rawToken, cookieMode)
}

// @Summary Login
// @Description Log in to an existing user account and issue a session cookie
// @Tags auth
// @Accept json
// @Produce json
// @Param request body LoginRequest true "Login Credentials"
// @Success 200 {object} AuthResponse
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Router /auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	cookieMode, ok := authRequestMode(c)
	if !ok {
		return
	}
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if len(req.Password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password exceeds 72 bytes"})
		return
	}
	if !limits.Check(c, h.limiter, "login-account", strings.ToLower(strings.TrimSpace(req.Email)), limits.LoginAccount, false) {
		return
	}

	ipAddress := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")

	resp, rawToken, err := h.sessSvc.Login(c.Request.Context(), &req, ipAddress, userAgent, h.replacedCookie(c, cookieMode))
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": ErrInvalidCredentials.Error()})
		} else {
			slog.Error("failed to create login session", "err", err)
			apierrors.HandleError(c, apierrors.NewInternal("Unable to create session"))
		}
		return
	}

	h.finishAuthentication(c, http.StatusOK, resp, rawToken, cookieMode)
}

// @Summary Me
// @Description Get current user details (Legacy endpoint)
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} UserDTO
// @Failure 401 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /auth/me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	userID, ok := userIDValue.(int64)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid user id in context"})
		return
	}

	user, err := h.svc.GetUserDetails(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	c.JSON(http.StatusOK, user)
}

// SessionIdentity lets a browser discover the public ID of its current cookie
// session during migration from older clients. It never returns a credential.
func (h *AuthHandler) SessionIdentity(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"session_id": strconv.FormatInt(c.GetInt64("session_id"), 10)})
}

// POST /auth/logout (current session only)
func (h *AuthHandler) Logout(c *gin.Context) {
	userID, sessionID := c.GetInt64("user_id"), c.GetInt64("session_id")
	if userID <= 0 || sessionID <= 0 {
		apierrors.HandleError(c, apierrors.NewUnauthorized("unauthorized"))
		return
	}

	// Revoke the session already authenticated by the middleware. A concurrent
	// deletion means the session is already gone and logout can succeed.
	if err := h.sessSvc.RevokeSession(c.Request.Context(), userID, sessionID); err != nil && !errors.Is(err, ErrSessionNotFound) {
		slog.Error("failed to revoke session during logout", "err", err)
		apierrors.HandleError(c, apierrors.NewInternal("Unable to revoke session"))
		return
	}

	// Revocation invalidates the cookie credential. A logout response cannot
	// conditionally expire a cookie by value: it may arrive after a newer
	// login and delete that login's cookie instead. Leave cookie replacement
	// to successful authentication; revoked cookies cannot authenticate.

	c.JSON(http.StatusOK, gin.H{"message": "successfully logged out"})
}

// POST /auth/logout-all
func (h *AuthHandler) LogoutAll(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	userID, ok := userIDValue.(int64)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid user id"})
		return
	}

	if err := h.sessSvc.LogoutAll(c.Request.Context(), userID); err != nil {
		apierrors.HandleError(c, err)
		return
	}

	// As with single-session logout, avoid modifying the shared cookie in
	// a response that may arrive after a successful new login.

	c.JSON(http.StatusOK, gin.H{"message": "successfully logged out from all devices"})
}

// GET /users/me/devices
func (h *AuthHandler) GetDevices(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		apierrors.HandleError(c, apierrors.NewUnauthorized("unauthorized"))
		return
	}
	userID := userIDValue.(int64)

	devices, err := h.sessSvc.ListDevices(c.Request.Context(), userID)
	if err != nil {
		apierrors.HandleError(c, err)
		return
	}

	c.JSON(http.StatusOK, devices)
}

// GET /users/me/sessions
func (h *AuthHandler) GetSessions(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		apierrors.HandleError(c, apierrors.NewUnauthorized("unauthorized"))
		return
	}
	userID := userIDValue.(int64)

	sessions, err := h.sessSvc.ListSessions(c.Request.Context(), userID)
	if err != nil {
		apierrors.HandleError(c, err)
		return
	}

	// Include the current session ID so the client can highlight it
	currentSessionID := int64(0)
	if v, ok := c.Get("session_id"); ok {
		currentSessionID = v.(int64)
	}

	c.JSON(http.StatusOK, gin.H{
		"sessions":           sessions,
		"current_session_id": strconv.FormatInt(currentSessionID, 10),
	})
}

// DELETE /users/me/devices/:id
func (h *AuthHandler) DeleteDevice(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		apierrors.HandleError(c, apierrors.NewUnauthorized("unauthorized"))
		return
	}
	userID := userIDValue.(int64)

	idStr := c.Param("id")
	deviceID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		apierrors.HandleError(c, apierrors.NewBadRequest("invalid device id"))
		return
	}

	err = h.sessSvc.RevokeDevice(c.Request.Context(), userID, deviceID)
	if err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			apierrors.HandleError(c, apierrors.NewNotFound("device not found"))
			return
		}
		apierrors.HandleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "device revoked successfully"})
}

// DELETE /users/me/sessions/:id
func (h *AuthHandler) DeleteSession(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		apierrors.HandleError(c, apierrors.NewUnauthorized("unauthorized"))
		return
	}
	userID := userIDValue.(int64)

	idStr := c.Param("id")
	sessionID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		apierrors.HandleError(c, apierrors.NewBadRequest("invalid session id"))
		return
	}

	err = h.sessSvc.RevokeSession(c.Request.Context(), userID, sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			apierrors.HandleError(c, apierrors.NewNotFound("session not found"))
			return
		}
		apierrors.HandleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "session revoked successfully"})
}
