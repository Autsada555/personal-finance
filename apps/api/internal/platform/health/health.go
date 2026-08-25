package health

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
)

type Check func(context.Context) error

type Handler struct {
	checks map[string]Check
}

func New(checks map[string]Check) Handler {
	copyChecks := make(map[string]Check, len(checks))
	for name, check := range checks {
		copyChecks[name] = check
	}
	return Handler{checks: copyChecks}
}

func (h Handler) Liveness(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "ok"}})
}

func (h Handler) Readiness(c *gin.Context) {
	type result struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}

	names := make([]string, 0, len(h.checks))
	for name := range h.checks {
		names = append(names, name)
	}
	sort.Strings(names)
	results := make([]result, 0, len(names))
	ready := true
	for _, name := range names {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		err := h.checks[name](ctx)
		cancel()
		status := "ok"
		if err != nil {
			status = "unavailable"
			ready = false
		}
		results = append(results, result{Name: name, Status: status})
	}

	statusCode := http.StatusOK
	status := "ready"
	if !ready {
		statusCode = http.StatusServiceUnavailable
		status = "not_ready"
	}
	c.JSON(statusCode, gin.H{"data": gin.H{"status": status, "checks": results}})
}
