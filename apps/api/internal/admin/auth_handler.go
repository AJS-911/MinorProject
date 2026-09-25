package admin

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/auth"
	"mira-stream/api/internal/middleware"
	"mira-stream/api/internal/respond"
)

type AuthHandler struct {
	tokens   *auth.Manager
	username string
	password string
}

func NewAuthHandler(tokens *auth.Manager, username, password string) *AuthHandler {
	return &AuthHandler{tokens: tokens, username: username, password: password}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.Username == "" || request.Password == "" {
		respond.Error(c, http.StatusBadRequest, "username and password are required")
		return
	}

	usernameMatches := subtle.ConstantTimeCompare([]byte(request.Username), []byte(h.username)) == 1
	passwordMatches := subtle.ConstantTimeCompare([]byte(request.Password), []byte(h.password)) == 1
	if !usernameMatches || !passwordMatches {
		respond.Error(c, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, expiresAt, err := h.tokens.IssueAdminToken(h.username)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "expires_at": expiresAt, "username": h.username})
}

func (h *AuthHandler) Me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"username": middleware.Subject(c)})
}
