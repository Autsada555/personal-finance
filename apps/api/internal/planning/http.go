package planning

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
	group := v1.Group("")
	group.Use(authenticate)
	group.GET("/budgets", h.ListBudgets)
	group.POST("/budgets", csrf, h.CreateBudget)
	group.GET("/goals", h.ListGoals)
	group.POST("/goals", csrf, h.CreateGoal)
	group.POST("/goals/:id/contributions", csrf, h.ContributeGoal)
	group.GET("/bills", h.ListBills)
	group.POST("/bills", csrf, h.CreateBill)
	group.POST("/bills/:id/pay", csrf, h.PayBill)
	group.GET("/subscriptions", h.ListSubscriptions)
	group.POST("/subscriptions", csrf, h.CreateSubscription)
	group.GET("/debts", h.ListDebts)
	group.POST("/debts", csrf, h.CreateDebt)
	group.POST("/debts/:id/payments", csrf, h.PayDebt)
	group.GET("/assets", h.ListAssets)
	group.POST("/assets", csrf, h.CreateAsset)
}

func (h HTTPHandler) CreateBudget(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in BudgetInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateBudget(c.Request.Context(), user.ID, in)
	created(c, "budget", item, err)
}
func (h HTTPHandler) ListBudgets(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListBudgets(c.Request.Context(), user.ID)
	listed(c, "budgets", items, len(items), err)
}
func (h HTTPHandler) CreateGoal(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in GoalInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateGoal(c.Request.Context(), user.ID, in)
	created(c, "goal", item, err)
}
func (h HTTPHandler) ListGoals(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListGoals(c.Request.Context(), user.ID)
	listed(c, "goals", items, len(items), err)
}
func (h HTTPHandler) ContributeGoal(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in ContributionInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.ContributeGoal(c.Request.Context(), user.ID, c.Param("id"), in)
	created(c, "contribution", item, err)
}
func (h HTTPHandler) CreateBill(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in BillInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateBill(c.Request.Context(), user.ID, in)
	created(c, "bill", item, err)
}
func (h HTTPHandler) ListBills(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListBills(c.Request.Context(), user.ID)
	listed(c, "bills", items, len(items), err)
}
func (h HTTPHandler) PayBill(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in struct {
		TransactionID string `json:"transaction_id"`
	}
	if !bind(c, &in) {
		return
	}
	err := h.service.MarkBillPaid(c.Request.Context(), user.ID, c.Param("id"), in.TransactionID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h HTTPHandler) CreateSubscription(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in SubscriptionInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateSubscription(c.Request.Context(), user.ID, in)
	created(c, "subscription", item, err)
}
func (h HTTPHandler) ListSubscriptions(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListSubscriptions(c.Request.Context(), user.ID)
	listed(c, "subscriptions", items, len(items), err)
}
func (h HTTPHandler) CreateDebt(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in DebtInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateDebt(c.Request.Context(), user.ID, in)
	created(c, "debt", item, err)
}
func (h HTTPHandler) ListDebts(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListDebts(c.Request.Context(), user.ID)
	listed(c, "debts", items, len(items), err)
}
func (h HTTPHandler) PayDebt(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in DebtPaymentInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.PayDebt(c.Request.Context(), user.ID, c.Param("id"), in)
	created(c, "payment", item, err)
}
func (h HTTPHandler) CreateAsset(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var in AssetInput
	if !bind(c, &in) {
		return
	}
	item, err := h.service.CreateAsset(c.Request.Context(), user.ID, in)
	created(c, "asset", item, err)
}
func (h HTTPHandler) ListAssets(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	items, err := h.service.ListAssets(c.Request.Context(), user.ID)
	listed(c, "assets", items, len(items), err)
}

func bind(c *gin.Context, destination any) bool {
	if err := platformhttp.DecodeJSON(c.Writer, c.Request, destination); err != nil {
		planningError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return false
	}
	return true
}
func created(c *gin.Context, key string, value any, err error) {
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{key: value}})
}
func listed(c *gin.Context, key string, value any, count int, err error) {
	if err != nil {
		planningError(c, http.StatusInternalServerError, "PLANNING_LIST_FAILED", "Unable to load financial planning records")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{key: value}, "meta": gin.H{"count": count}})
}
func writeError(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		planningError(c, http.StatusNotFound, "PLANNING_RECORD_NOT_FOUND", "Financial planning record was not found")
		return
	}
	planningError(c, http.StatusUnprocessableEntity, "PLANNING_VALIDATION_ERROR", err.Error())
}
func planningError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
