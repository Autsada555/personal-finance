package portfolio

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

type HTTPHandler struct{ service Service }

func NewHTTPHandler(service Service) HTTPHandler { return HTTPHandler{service: service} }
func RegisterRoutes(v1 *gin.RouterGroup, h HTTPHandler, authenticate, csrf gin.HandlerFunc) {
	group := v1.Group("/portfolio")
	group.Use(authenticate)
	group.GET("/securities", h.ListSecurities)
	group.POST("/securities", csrf, h.CreateSecurity)
	group.POST("/securities/:id/prices", csrf, h.SetPrice)
	group.GET("/events", h.ListEvents)
	group.POST("/events", csrf, h.CreateEvent)
	group.GET("/holdings", h.Holdings)
}
func (h HTTPHandler) CreateSecurity(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in SecurityInput
	if !bindPortfolio(c, &in) {
		return
	}
	item, err := h.service.CreateSecurity(c.Request.Context(), user.ID, in)
	createdPortfolio(c, "security", item, err)
}
func (h HTTPHandler) ListSecurities(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListSecurities(c.Request.Context(), user.ID)
	listedPortfolio(c, "securities", items, len(items), err)
}
func (h HTTPHandler) CreateEvent(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in EventInput
	if !bindPortfolio(c, &in) {
		return
	}
	item, err := h.service.CreateEvent(c.Request.Context(), user.ID, in)
	createdPortfolio(c, "event", item, err)
}
func (h HTTPHandler) ListEvents(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.store.ListEvents(c.Request.Context(), user.ID, nil)
	listedPortfolio(c, "events", items, len(items), err)
}
func (h HTTPHandler) SetPrice(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in PriceInput
	if !bindPortfolio(c, &in) {
		return
	}
	item, err := h.service.SetManualPrice(c.Request.Context(), user.ID, c.Param("id"), in)
	createdPortfolio(c, "price", item, err)
}
func (h HTTPHandler) Holdings(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.Holdings(c.Request.Context(), user.ID)
	listedPortfolio(c, "holdings", items, len(items), err)
}
func bindPortfolio(c *gin.Context, value any) bool {
	if err := platformhttp.DecodeJSON(c.Writer, c.Request, value); err != nil {
		portfolioError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return false
	}
	return true
}
func createdPortfolio(c *gin.Context, key string, value any, err error) {
	if err != nil {
		writePortfolioError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{key: value}})
}
func listedPortfolio(c *gin.Context, key string, value any, count int, err error) {
	if err != nil {
		portfolioError(c, http.StatusInternalServerError, "PORTFOLIO_LIST_FAILED", "Unable to load portfolio")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{key: value}, "meta": gin.H{"count": count}})
}
func writePortfolioError(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		portfolioError(c, http.StatusNotFound, "PORTFOLIO_RECORD_NOT_FOUND", "Portfolio record was not found")
		return
	}
	portfolioError(c, http.StatusUnprocessableEntity, "PORTFOLIO_VALIDATION_ERROR", err.Error())
}
func portfolioError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
