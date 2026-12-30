package httphandler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health reports that the HTTP server is running.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}
