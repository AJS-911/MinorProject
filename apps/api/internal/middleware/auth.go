package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/auth"
	"mira-stream/api/internal/respond"
)

const subjectKey = "subject"

func RequireRole(tokens *auth.Manager, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !found || tokenString == "" {
			respond.Error(c, http.StatusUnauthorized, "missing or invalid token")
			return
		}

		claims, err := tokens.Parse(tokenString)
		if err != nil {
			respond.Error(c, http.StatusUnauthorized, "missing or invalid token")
			return
		}
		if claims.Role != role {
			respond.Error(c, http.StatusForbidden, "this token cannot be used for this endpoint")
			return
		}

		c.Set(subjectKey, claims.Subject)
		c.Next()
	}
}

func Subject(c *gin.Context) string {
	return c.GetString(subjectKey)
}
