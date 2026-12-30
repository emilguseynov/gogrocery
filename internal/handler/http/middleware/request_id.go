package middleware

import (
	"gogrocery/internal/requestid"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RequestID(c *gin.Context) {
	id := c.GetHeader("X-Request-ID")

	if err := uuid.Validate(id); err != nil {
		id = uuid.NewString()
	}

	c.Set("request_id", id)
	ctx := requestid.WithRequestID(c.Request.Context(), id)
	c.Request = c.Request.WithContext(ctx)
	c.Header("X-Request-ID", id)

	c.Next()
}
