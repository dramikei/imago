package middleware

import (
	"net/http"

	"github.com/dramikei/imago/internal/auth"
	"github.com/gin-gonic/gin"
)

// RequireRole aborts with 403 if the request's claims role is not in allowed.
func RequireRole(allowed ...auth.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl := ClaimsFrom(c)
		if cl == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
			return
		}
		if !cl.Role.In(allowed...) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}
