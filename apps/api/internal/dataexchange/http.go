package dataexchange

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
)

type HTTPHandler struct{ service Service }

func NewHTTPHandler(service Service) HTTPHandler { return HTTPHandler{service: service} }
func RegisterRoutes(v1 *gin.RouterGroup, h HTTPHandler, authenticate, csrf gin.HandlerFunc) {
	imports := v1.Group("/imports")
	imports.Use(authenticate)
	imports.POST("/csv", csrf, h.PreviewCSV)
	imports.POST("/:id/confirm", csrf, h.Confirm)
	exports := v1.Group("/exports")
	exports.Use(authenticate)
	exports.GET("/me", h.Export)
}
func (h HTTPHandler) PreviewCSV(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
	if err := c.Request.ParseMultipartForm(8 << 20); err != nil {
		exchangeError(c, http.StatusRequestEntityTooLarge, "IMPORT_TOO_LARGE", "CSV upload exceeds the allowed size")
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		exchangeError(c, http.StatusBadRequest, "IMPORT_FILE_REQUIRED", "CSV file is required")
		return
	}
	defer file.Close()
	if strings.ToLower(filepath.Ext(header.Filename)) != ".csv" {
		exchangeError(c, http.StatusUnsupportedMediaType, "IMPORT_TYPE_INVALID", "Only .csv files are accepted")
		return
	}
	preview, err := h.service.PreviewCSV(c.Request.Context(), user.ID, c.PostForm("account_id"), filepath.Base(header.Filename), file)
	if err != nil {
		writeExchangeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"preview": preview}})
}
func (h HTTPHandler) Confirm(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		exchangeError(c, http.StatusNotFound, "IMPORT_NOT_FOUND", "Import was not found")
		return
	}
	item, err := h.service.Confirm(c.Request.Context(), user.ID, id)
	if err != nil {
		writeExchangeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"import": item}})
}
func (h HTTPHandler) Export(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	document, err := h.service.Export(c.Request.Context(), user.ID)
	if err != nil {
		exchangeError(c, http.StatusInternalServerError, "EXPORT_FAILED", "Unable to create data export")
		return
	}
	name := "personal-finance-export-" + time.Now().UTC().Format("20060102T150405Z") + "-" + uuid.NewString() + ".json"
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/json; charset=utf-8", document)
}
func writeExchangeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		exchangeError(c, http.StatusNotFound, "IMPORT_NOT_FOUND", "Import or account was not found")
	case errors.Is(err, ErrDuplicateFile):
		exchangeError(c, http.StatusConflict, "IMPORT_DUPLICATE_FILE", "This exact CSV was already previewed for the account")
	default:
		exchangeError(c, http.StatusUnprocessableEntity, "IMPORT_VALIDATION_ERROR", err.Error())
	}
}
func exchangeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
