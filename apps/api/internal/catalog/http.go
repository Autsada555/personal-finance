package catalog

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

type HTTPHandler struct{ service Service }

func NewHTTPHandler(service Service) HTTPHandler { return HTTPHandler{service: service} }

func RegisterRoutes(v1 *gin.RouterGroup, handler HTTPHandler, authenticate, csrf gin.HandlerFunc) {
	group := v1.Group("/categories")
	group.Use(authenticate)
	group.GET("", handler.List)
	group.POST("", csrf, handler.Create)
	group.POST("/:id/archive", csrf, handler.Archive)
}

func (h HTTPHandler) List(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	includeArchived, _ := strconv.ParseBool(c.DefaultQuery("include_archived", "false"))
	items, err := h.service.List(c.Request.Context(), user.ID, includeArchived)
	if err != nil {
		categoryError(c, http.StatusInternalServerError, "CATEGORY_LIST_FAILED", "Unable to load categories")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"categories": items}, "meta": gin.H{"count": len(items)}})
}

func (h HTTPHandler) Create(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var input CreateInput
	if err := decode(c, &input); err != nil {
		categoryError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	item, err := h.service.Create(c.Request.Context(), user.ID, input)
	if err != nil {
		writeCategoryError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"category": item}})
}

func (h HTTPHandler) Archive(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		categoryError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Category ID is invalid")
		return
	}
	if err := h.service.Archive(c.Request.Context(), user.ID, id); err != nil {
		writeCategoryError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func decode(c *gin.Context, value any) error {
	return platformhttp.DecodeJSON(c.Writer, c.Request, value)
}

func writeCategoryError(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		categoryError(c, http.StatusNotFound, "CATEGORY_NOT_FOUND", "Category was not found")
		return
	}
	categoryError(c, http.StatusUnprocessableEntity, "CATEGORY_VALIDATION_ERROR", err.Error())
}

func categoryError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
