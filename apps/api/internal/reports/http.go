package reports

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
)

type HTTPHandler struct{ service Service }

func NewHTTPHandler(service Service) HTTPHandler { return HTTPHandler{service: service} }

func RegisterRoutes(v1 *gin.RouterGroup, handler HTTPHandler, authenticate gin.HandlerFunc) {
	group := v1.Group("/reports")
	group.Use(authenticate)
	group.GET("/dashboard", handler.Dashboard)
}

func (h HTTPHandler) Dashboard(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	location, err := time.LoadLocation(user.Timezone)
	if err != nil {
		reportError(c, http.StatusUnprocessableEntity, "INVALID_TIMEZONE", "Profile timezone is invalid")
		return
	}
	asOf := time.Now().In(location)
	if raw := c.Query("as_of"); raw != "" {
		asOf, err = time.ParseInLocation("2006-01-02", raw, location)
		if err != nil {
			reportError(c, http.StatusBadRequest, "VALIDATION_ERROR", "as_of must use YYYY-MM-DD")
			return
		}
	}
	result, err := h.service.Dashboard(c.Request.Context(), user.ID, asOf)
	if err != nil {
		reportError(c, http.StatusInternalServerError, "REPORT_FAILED", "Unable to calculate dashboard")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"dashboard": result}})
}

func reportError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
