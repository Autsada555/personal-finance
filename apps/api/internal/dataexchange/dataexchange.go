package dataexchange

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
	"github.com/srkcp/personal-finance/apps/api/internal/ledger"
)

var (
	ErrNotFound      = errors.New("import not found")
	ErrDuplicateFile = errors.New("file was already imported")
)

type Import struct {
	ID             uuid.UUID `json:"id"`
	UserID         uuid.UUID `json:"-"`
	AccountID      uuid.UUID `json:"account_id"`
	FileName       string    `json:"file_name"`
	Checksum       []byte    `json:"-"`
	Status         string    `json:"status"`
	TotalCount     int       `json:"total_count"`
	ValidCount     int       `json:"valid_count"`
	InvalidCount   int       `json:"invalid_count"`
	DuplicateCount int       `json:"duplicate_count"`
	CreatedAt      time.Time `json:"created_at"`
}
type Row struct {
	Number     int                           `json:"row_number"`
	Raw        map[string]string             `json:"raw"`
	Normalized ledger.CreateTransactionInput `json:"normalized"`
	Decision   string                        `json:"decision"`
	ErrorCode  string                        `json:"error_code,omitempty"`
}
type Preview struct {
	Import Import `json:"import"`
	Rows   []Row  `json:"rows"`
}
type Store interface {
	OwnsAccount(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	CreatePreview(context.Context, Import, []Row) error
	GetImport(context.Context, uuid.UUID, uuid.UUID) (Import, error)
	ValidRows(context.Context, uuid.UUID, uuid.UUID) ([]Row, error)
	MarkConfirmed(context.Context, uuid.UUID, uuid.UUID, int, time.Time) error
	Export(context.Context, uuid.UUID, time.Time) ([]byte, error)
}
type Service struct {
	store       Store
	ledgerStore ledger.Store
	now         func() time.Time
}

func NewService(store Store, ledgerStore ledger.Store) Service {
	return Service{store: store, ledgerStore: ledgerStore, now: time.Now}
}

func (s Service) PreviewCSV(ctx context.Context, userID uuid.UUID, accountRaw, fileName string, reader io.Reader) (Preview, error) {
	accountID, err := uuid.Parse(accountRaw)
	if err != nil {
		return Preview{}, ErrNotFound
	}
	owned, err := s.store.OwnsAccount(ctx, userID, accountID)
	if err != nil {
		return Preview{}, err
	}
	if !owned {
		return Preview{}, ErrNotFound
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" || len(fileName) > 255 {
		return Preview{}, errors.New("file name is invalid")
	}
	hasher := sha256.New()
	parser := csv.NewReader(io.TeeReader(reader, hasher))
	parser.ReuseRecord = false
	headers, err := parser.Read()
	if err != nil {
		return Preview{}, errors.New("CSV header is invalid")
	}
	if len(headers) > 40 {
		return Preview{}, errors.New("CSV has too many columns")
	}
	positions := map[string]int{}
	for index, header := range headers {
		header = strings.TrimPrefix(strings.TrimSpace(header), "\ufeff")
		if header == "" {
			return Preview{}, errors.New("CSV header contains an empty column")
		}
		if _, exists := positions[header]; exists {
			return Preview{}, errors.New("CSV header contains duplicate columns")
		}
		positions[header] = index
	}
	for _, required := range []string{"transaction_date", "type", "amount", "currency_code", "category_id"} {
		if _, exists := positions[required]; !exists {
			return Preview{}, fmt.Errorf("CSV is missing required column %s", required)
		}
	}
	rows := []Row{}
	valid, invalid := 0, 0
	for number := 2; ; number++ {
		record, readErr := parser.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return Preview{}, fmt.Errorf("CSV row %d is malformed", number)
		}
		if len(rows) >= 5000 {
			return Preview{}, errors.New("CSV exceeds the 5000 row limit")
		}
		raw := map[string]string{}
		for header, index := range positions {
			raw[header] = strings.TrimSpace(record[index])
		}
		normalized := ledger.CreateTransactionInput{AccountID: accountID.String(), Type: raw["type"], Amount: raw["amount"], Currency: strings.ToUpper(raw["currency_code"]), CategoryID: raw["category_id"], TransactionDate: raw["transaction_date"], Description: raw["description"], Notes: raw["notes"], Reference: raw["reference"], Status: "posted"}
		decision, code := "valid", ""
		if !oneOf(normalized.Type, "income", "expense") {
			decision, code = "invalid", "UNSUPPORTED_TYPE"
		} else if _, err := finance.ParseMoney(normalized.Amount, normalized.Currency, false); err != nil {
			decision, code = "invalid", "INVALID_AMOUNT"
		} else if _, err := time.Parse("2006-01-02", normalized.TransactionDate); err != nil {
			decision, code = "invalid", "INVALID_DATE"
		} else if _, err := uuid.Parse(normalized.CategoryID); err != nil {
			decision, code = "invalid", "INVALID_CATEGORY"
		}
		if decision == "valid" {
			valid++
		} else {
			invalid++
		}
		rows = append(rows, Row{Number: number - 1, Raw: raw, Normalized: normalized, Decision: decision, ErrorCode: code})
	}
	if len(rows) == 0 {
		return Preview{}, errors.New("CSV contains no data rows")
	}
	now := s.now().UTC()
	item := Import{ID: uuid.New(), UserID: userID, AccountID: accountID, FileName: fileName, Checksum: hasher.Sum(nil), Status: "previewed", TotalCount: len(rows), ValidCount: valid, InvalidCount: invalid, CreatedAt: now}
	if err := s.store.CreatePreview(ctx, item, rows); err != nil {
		return Preview{}, err
	}
	return Preview{Import: item, Rows: rows}, nil
}
func (s Service) Confirm(ctx context.Context, userID, importID uuid.UUID) (Import, error) {
	item, err := s.store.GetImport(ctx, userID, importID)
	if err != nil {
		return Import{}, err
	}
	if item.Status == "confirmed" {
		return item, nil
	}
	if item.InvalidCount > 0 {
		return Import{}, errors.New("resolve or exclude every invalid row before confirmation")
	}
	rows, err := s.store.ValidRows(ctx, userID, importID)
	if err != nil {
		return Import{}, err
	}
	err = s.ledgerStore.WithinTransaction(ctx, func(transactional ledger.Store) error {
		service := ledger.NewService(transactional)
		for _, row := range rows {
			if _, err := service.CreateTransaction(ctx, userID, fmt.Sprintf("import-%s-%d", importID, row.Number), row.Normalized); err != nil {
				return fmt.Errorf("import row %d: %w", row.Number, err)
			}
		}
		return nil
	})
	if err != nil {
		return Import{}, err
	}
	if err := s.store.MarkConfirmed(ctx, userID, importID, len(rows), s.now().UTC()); err != nil {
		return Import{}, err
	}
	item.Status = "confirmed"
	item.ValidCount = len(rows)
	return item, nil
}
func (s Service) Export(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	return s.store.Export(ctx, userID, s.now().UTC())
}
func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
