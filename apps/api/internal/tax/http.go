package tax

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

type HTTPHandler struct{ service EstimateService }

func NewHTTPHandler(service EstimateService) HTTPHandler { return HTTPHandler{service: service} }
func RegisterRoutes(v1 *gin.RouterGroup, h HTTPHandler, authenticate, csrf gin.HandlerFunc) {
	group := v1.Group("/tax")
	group.Use(authenticate)
	group.GET("/rule-sets", h.ListRules)
	group.POST("/estimates", csrf, h.Calculate)
}
func (h HTTPHandler) ListRules(c *gin.Context) {
	rules, err := h.service.ListRules(c.Request.Context())
	if err != nil {
		taxError(c, http.StatusInternalServerError, "TAX_RULES_UNAVAILABLE", "Unable to load verified tax rules")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"rule_sets": rules}, "meta": gin.H{"count": len(rules)}})
}
func (h HTTPHandler) Calculate(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var request EstimateRequest
	if err := platformhttp.DecodeJSON(c.Writer, c.Request, &request); err != nil {
		taxError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	estimate, err := h.service.Calculate(c.Request.Context(), user.ID, request)
	if err != nil {
		if errors.Is(err, ErrNoRuleSet) {
			taxError(c, http.StatusUnprocessableEntity, "TAX_RULE_NOT_AVAILABLE", "No matching externally verified tax rule is active")
			return
		}
		taxError(c, http.StatusUnprocessableEntity, "TAX_CALCULATION_FAILED", err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"estimate": estimate}})
}
func taxError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
