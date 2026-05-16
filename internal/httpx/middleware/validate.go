package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

var validate = validator.New()

// Validator returns the singleton used for ad-hoc validation in handlers.
func Validator() *validator.Validate { return validate }

// BindJSON parses a JSON body into T and runs validator rules.
// On failure, it writes a 400 with structured errors and returns ok=false.
func BindJSON[T any](c *gin.Context) (T, bool) {
	var t T
	if err := c.ShouldBindJSON(&t); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid json body", "detail": err.Error()})
		return t, false
	}
	if err := validate.Struct(t); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "validation failed", "detail": formatValidationErr(err)})
		return t, false
	}
	return t, true
}

// BindQuery parses query params into T and validates.
func BindQuery[T any](c *gin.Context) (T, bool) {
	var t T
	if err := c.ShouldBindQuery(&t); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid query", "detail": err.Error()})
		return t, false
	}
	if err := validate.Struct(t); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "validation failed", "detail": formatValidationErr(err)})
		return t, false
	}
	return t, true
}

func formatValidationErr(err error) any {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return err.Error()
	}
	out := make([]map[string]string, 0, len(ve))
	for _, fe := range ve {
		out = append(out, map[string]string{
			"field": fe.Field(),
			"rule":  fe.Tag(),
			"param": fe.Param(),
		})
	}
	return out
}
