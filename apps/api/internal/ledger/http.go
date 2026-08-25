package ledger

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	platformhttp "github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
)

type HTTPHandler struct {
	service Service
}

func NewHTTPHandler(service Service) HTTPHandler {
	return HTTPHandler{service: service}
}

func RegisterRoutes(v1 *gin.RouterGroup, handler HTTPHandler, authenticate, csrf gin.HandlerFunc) {
	accounts := v1.Group("/accounts")
	accounts.Use(authenticate)
	accounts.GET("", handler.ListAccounts)
	accounts.POST("", csrf, handler.CreateAccount)
	accounts.POST("/:id/archive", csrf, handler.ArchiveAccount)

	transactions := v1.Group("/transactions")
	transactions.Use(authenticate)
	transactions.GET("", handler.ListTransactions)
	transactions.POST("", csrf, handler.CreateTransaction)
	transactions.POST("/transfers", csrf, handler.CreateTransfer)
	transactions.POST("/:id/void", csrf, handler.VoidTransaction)
}

func (h HTTPHandler) CreateAccount(c *gin.Context) {
	user, ok := identity.UserFromContext(c)
	if !ok {
		ledgerError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required")
		return
	}
	var request struct {
		Name             string `json:"name"`
		Type             string `json:"type"`
		BalanceSide      string `json:"balance_side"`
		Currency         string `json:"currency_code"`
		OpeningBalance   string `json:"opening_balance"`
		OpeningDate      string `json:"opening_date"`
		Institution      string `json:"institution"`
		MaskedIdentifier string `json:"account_identifier_masked"`
		Notes            string `json:"notes"`
	}
	if err := decodeLedgerJSON(c, &request); err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	account, err := h.service.CreateAccount(c.Request.Context(), user.ID, CreateAccountInput{
		Name: request.Name, Type: request.Type, Side: request.BalanceSide, Currency: request.Currency,
		OpeningBalance: request.OpeningBalance, OpeningDate: request.OpeningDate, Institution: request.Institution,
		MaskedIdentifier: request.MaskedIdentifier, Notes: request.Notes,
	})
	if err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"account": account}})
}

func (h HTTPHandler) ListAccounts(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	includeArchived, _ := strconv.ParseBool(c.DefaultQuery("include_archived", "false"))
	accounts, err := h.service.ListAccounts(c.Request.Context(), user.ID, includeArchived)
	if err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"accounts": accounts}, "meta": gin.H{"count": len(accounts)}})
}

func (h HTTPHandler) ArchiveAccount(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	accountID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Account ID is invalid")
		return
	}
	if err := h.service.ArchiveAccount(c.Request.Context(), user.ID, accountID); err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h HTTPHandler) CreateTransaction(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var request CreateTransactionInput
	if err := decodeLedgerJSON(c, &request); err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	transaction, err := h.service.CreateTransaction(c.Request.Context(), user.ID, c.GetHeader("Idempotency-Key"), request)
	if err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"transaction": transaction}})
}

func (h HTTPHandler) CreateTransfer(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	var request CreateTransferInput
	if err := decodeLedgerJSON(c, &request); err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	transaction, err := h.service.CreateTransfer(c.Request.Context(), user.ID, c.GetHeader("Idempotency-Key"), request)
	if err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"transaction": transaction}})
}

func (h HTTPHandler) ListTransactions(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	transactions, err := h.service.ListTransactions(c.Request.Context(), user.ID, limit)
	if err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"transactions": transactions}, "meta": gin.H{"count": len(transactions), "limit": limit}})
}

func (h HTTPHandler) VoidTransaction(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	transactionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Transaction ID is invalid")
		return
	}
	var request struct {
		Reason string `json:"reason"`
	}
	if err := decodeLedgerJSON(c, &request); err != nil {
		ledgerError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Request body is invalid")
		return
	}
	if err := h.service.VoidTransaction(c.Request.Context(), user.ID, transactionID, request.Reason); err != nil {
		writeLedgerDomainError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func decodeLedgerJSON(c *gin.Context, destination any) error {
	return platformhttp.DecodeJSON(c.Writer, c.Request, destination)
}

func writeLedgerDomainError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		ledgerError(c, http.StatusNotFound, "FINANCIAL_RECORD_NOT_FOUND", "Financial record was not found")
	case errors.Is(err, ErrArchivedAccount):
		ledgerError(c, http.StatusConflict, "ACCOUNT_ARCHIVED", "Archived account cannot receive new transactions")
	case errors.Is(err, ErrIdempotencyConflict):
		ledgerError(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency key was already used for a different request")
	case errors.Is(err, finance.ErrSplitMismatch):
		ledgerError(c, http.StatusUnprocessableEntity, "SPLIT_TOTAL_MISMATCH", "Split totals must exactly equal the transaction amount")
	case errors.Is(err, finance.ErrInvalidTransfer):
		ledgerError(c, http.StatusUnprocessableEntity, "INVALID_TRANSFER", "Transfer is invalid")
	default:
		message := strings.TrimSpace(err.Error())
		if message == "" {
			message = "Financial data is invalid"
		}
		ledgerError(c, http.StatusUnprocessableEntity, "FINANCIAL_VALIDATION_ERROR", message)
	}
}

func ledgerError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
