package calculators

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

type HTTPHandler struct{}

func RegisterRoutes(v1 *gin.RouterGroup, authenticate, csrf gin.HandlerFunc) {
	group := v1.Group("/calculators")
	group.Use(authenticate, csrf)
	handler := HTTPHandler{}
	group.POST("/spending-forecast", handler.Forecast)
	group.POST("/emergency-fund", handler.EmergencyFund)
	group.POST("/amortization", handler.Amortization)
	group.POST("/debt-payoff", handler.DebtPayoff)
}
func (HTTPHandler) Forecast(c *gin.Context) {
	var in struct {
		Spent       string `json:"spent"`
		Budget      string `json:"budget"`
		ElapsedDays int    `json:"elapsed_days"`
		TotalDays   int    `json:"total_days"`
	}
	if !bind(c, &in) {
		return
	}
	spent, err := nonNegative(in.Spent)
	if err != nil {
		calculationError(c, err)
		return
	}
	budget, err := nonNegative(in.Budget)
	if err != nil {
		calculationError(c, err)
		return
	}
	result, err := finance.ProjectSpending(spent, budget, in.ElapsedDays, in.TotalDays)
	if err != nil {
		calculationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"forecast": result, "method": "linear_daily_run_rate", "disclaimer": "Estimate only"}})
}
func (HTTPHandler) EmergencyFund(c *gin.Context) {
	var in struct {
		EssentialMonthlyExpenses string `json:"essential_monthly_expenses"`
		TargetMonths             int    `json:"target_months"`
	}
	if !bind(c, &in) {
		return
	}
	expenses, err := nonNegative(in.EssentialMonthlyExpenses)
	if err != nil {
		calculationError(c, err)
		return
	}
	target, err := finance.EmergencyFundTarget(expenses, in.TargetMonths)
	if err != nil {
		calculationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"target_amount": target.String(), "target_months": in.TargetMonths, "disclaimer": "Optional planning estimate, not mandatory financial advice"}})
}
func (HTTPHandler) Amortization(c *gin.Context) {
	var in struct {
		Principal      string `json:"principal"`
		AnnualRate     string `json:"annual_rate"`
		Periods        int    `json:"periods"`
		PeriodsPerYear int    `json:"periods_per_year"`
		Scale          int32  `json:"scale"`
	}
	if !bind(c, &in) {
		return
	}
	principal, err := positive(in.Principal)
	if err != nil {
		calculationError(c, err)
		return
	}
	rate, err := nonNegative(in.AnnualRate)
	if err != nil {
		calculationError(c, err)
		return
	}
	rows, err := finance.Amortize(principal, rate, in.Periods, in.PeriodsPerYear, in.Scale)
	if err != nil {
		calculationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"schedule": rows, "disclaimer": "Simulation only"}})
}
func (HTTPHandler) DebtPayoff(c *gin.Context) {
	var in struct {
		Strategy     finance.PayoffStrategy `json:"strategy"`
		ExtraPayment string                 `json:"extra_payment"`
		Scale        int32                  `json:"scale"`
		Debts        []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Balance        string `json:"balance"`
			AnnualRate     string `json:"annual_rate"`
			MinimumPayment string `json:"minimum_payment"`
			CustomPriority int    `json:"custom_priority"`
		} `json:"debts"`
	}
	if !bind(c, &in) {
		return
	}
	if len(in.Debts) > 100 {
		calculationError(c, finance.ErrInvalidAmount)
		return
	}
	extra, err := nonNegative(in.ExtraPayment)
	if err != nil {
		calculationError(c, err)
		return
	}
	debts := make([]finance.DebtSimulationInput, 0, len(in.Debts))
	for _, item := range in.Debts {
		id, err := uuid.Parse(item.ID)
		if err != nil {
			calculationError(c, finance.ErrInvalidAmount)
			return
		}
		balance, err := nonNegative(item.Balance)
		if err != nil {
			calculationError(c, err)
			return
		}
		rate, err := nonNegative(item.AnnualRate)
		if err != nil {
			calculationError(c, err)
			return
		}
		minimum, err := nonNegative(item.MinimumPayment)
		if err != nil {
			calculationError(c, err)
			return
		}
		debts = append(debts, finance.DebtSimulationInput{ID: id, Name: item.Name, Balance: balance, AnnualRate: rate, MinimumPayment: minimum, CustomPriority: item.CustomPriority})
	}
	result, err := finance.SimulateDebtPayoff(debts, extra, in.Strategy, in.Scale)
	if err != nil {
		calculationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"simulation": result, "disclaimer": "Simulation only"}})
}
func bind(c *gin.Context, value any) bool {
	if err := platformhttp.DecodeJSON(c.Writer, c.Request, value); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "VALIDATION_ERROR", "message": "Request body is invalid", "request_id": c.Writer.Header().Get("X-Request-ID")}})
		return false
	}
	return true
}
func positive(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(raw)
	if err != nil || !value.IsPositive() {
		return decimal.Zero, finance.ErrInvalidAmount
	}
	return value, nil
}
func nonNegative(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(raw)
	if err != nil || value.IsNegative() {
		return decimal.Zero, finance.ErrInvalidAmount
	}
	return value, nil
}
func calculationError(c *gin.Context, err error) {
	c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{"code": "CALCULATION_INPUT_INVALID", "message": err.Error(), "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
