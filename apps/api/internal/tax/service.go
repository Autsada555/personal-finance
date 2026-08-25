package tax

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RuleSummary struct {
	ID             string `json:"id"`
	CountryCode    string `json:"country_code"`
	AuthorityCode  string `json:"authority_code"`
	TaxRegime      string `json:"tax_regime"`
	ResidencyClass string `json:"residency_class"`
	FilingStatus   string `json:"filing_status,omitempty"`
	TaxYear        int    `json:"tax_year"`
	Version        string `json:"version"`
	Currency       string `json:"currency_code"`
	VerifiedAt     string `json:"verified_at"`
}
type Estimate struct {
	ID           uuid.UUID `json:"id"`
	Result       Result    `json:"result"`
	Completeness string    `json:"completeness"`
	CalculatedAt time.Time `json:"calculated_at"`
}
type EstimateRequest struct {
	Selection    Selection `json:"selection"`
	Input        Input     `json:"input"`
	Completeness string    `json:"completeness"`
}

type RuleRepository interface {
	ListActive(context.Context) ([]RuleSet, error)
	SaveEstimate(context.Context, uuid.UUID, uuid.UUID, int, []byte, []byte, []byte, string, time.Time) (uuid.UUID, error)
}
type EstimateService struct {
	repository RuleRepository
	now        func() time.Time
}

func NewEstimateService(repository RuleRepository) EstimateService {
	return EstimateService{repository: repository, now: time.Now}
}
func (s EstimateService) ListRules(ctx context.Context) ([]RuleSummary, error) {
	rules, err := s.repository.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]RuleSummary, 0, len(rules))
	for _, rule := range rules {
		verified := ""
		if rule.VerifiedAt != nil {
			verified = rule.VerifiedAt.Format("2006-01-02")
		}
		result = append(result, RuleSummary{ID: rule.ID, CountryCode: rule.CountryCode, AuthorityCode: rule.AuthorityCode, TaxRegime: rule.TaxRegime, ResidencyClass: rule.ResidencyClass, FilingStatus: rule.FilingStatus, TaxYear: rule.TaxYear, Version: rule.SemanticVersion, Currency: rule.Currency, VerifiedAt: verified})
	}
	return result, nil
}
func (s EstimateService) Calculate(ctx context.Context, userID uuid.UUID, request EstimateRequest) (Estimate, error) {
	if request.Completeness != "complete" && request.Completeness != "incomplete" {
		return Estimate{}, errors.New("estimate completeness must be complete or incomplete")
	}
	rules, err := s.repository.ListActive(ctx)
	if err != nil {
		return Estimate{}, err
	}
	rule, err := Select(rules, request.Selection)
	if err != nil {
		return Estimate{}, err
	}
	result, err := Calculate(rule, request.Input)
	if err != nil {
		return Estimate{}, err
	}
	snapshot, err := json.Marshal(request)
	if err != nil {
		return Estimate{}, err
	}
	document, err := json.Marshal(result)
	if err != nil {
		return Estimate{}, err
	}
	checksum := sha256.Sum256(snapshot)
	ruleID, err := uuid.Parse(rule.ID)
	if err != nil {
		return Estimate{}, errors.New("configured tax rule ID is invalid")
	}
	now := s.now().UTC()
	id, err := s.repository.SaveEstimate(ctx, userID, ruleID, rule.TaxYear, snapshot, checksum[:], document, request.Completeness, now)
	if err != nil {
		return Estimate{}, err
	}
	return Estimate{ID: id, Result: result, Completeness: request.Completeness, CalculatedAt: now}, nil
}

type ruleDocument struct {
	SchemaVersion        string            `json:"schema_version"`
	Rounding             RoundingRule      `json:"rounding"`
	IncomeCodes          []string          `json:"income_codes"`
	WithholdingCodes     []string          `json:"withholding_codes"`
	ExpenseRules         []RateWithCapRule `json:"expense_rules"`
	Allowances           []FixedRule       `json:"allowances"`
	DeductionCaps        map[string]string `json:"deduction_caps"`
	Brackets             []Bracket         `json:"brackets"`
	NonRefundableCredits map[string]string `json:"non_refundable_credits"`
	RefundableCredits    map[string]string `json:"refundable_credits"`
}
type PostgresRuleRepository struct{ pool *pgxpool.Pool }

func NewPostgresRuleRepository(pool *pgxpool.Pool) *PostgresRuleRepository {
	return &PostgresRuleRepository{pool: pool}
}
func (r *PostgresRuleRepository) ListActive(ctx context.Context) ([]RuleSet, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,country_code,authority_code,tax_regime,residency_class,COALESCE(filing_status,''),tax_year,effective_from,effective_to,schema_version,semantic_version,status,currency_code,rules_document,content_checksum,source_references,verified_at,COALESCE(verified_by,'') FROM tax_rule_sets WHERE status='active' ORDER BY country_code,tax_year,semantic_version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []RuleSet{}
	for rows.Next() {
		var rule RuleSet
		var id uuid.UUID
		var schemaVersion string
		var documentJSON, sourceJSON []byte
		var checksum []byte
		if err := rows.Scan(&id, &rule.CountryCode, &rule.AuthorityCode, &rule.TaxRegime, &rule.ResidencyClass, &rule.FilingStatus, &rule.TaxYear, &rule.EffectiveFrom, &rule.EffectiveTo, &schemaVersion, &rule.SemanticVersion, &rule.Status, &rule.Currency, &documentJSON, &checksum, &sourceJSON, &rule.VerifiedAt, &rule.VerifiedBy); err != nil {
			return nil, err
		}
		var document ruleDocument
		if err := json.Unmarshal(documentJSON, &document); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sourceJSON, &rule.Sources); err != nil {
			return nil, err
		}
		rule.ID = id.String()
		rule.SchemaVersion = schemaVersion
		rule.ContentChecksum = hex.EncodeToString(checksum)
		rule.ExpenseRules = document.ExpenseRules
		rule.IncomeCodes = document.IncomeCodes
		rule.WithholdingCodes = document.WithholdingCodes
		rule.Allowances = document.Allowances
		rule.DeductionCaps = document.DeductionCaps
		rule.Brackets = document.Brackets
		rule.NonRefundableCredits = document.NonRefundableCredits
		rule.RefundableCredits = document.RefundableCredits
		rule.Rounding = document.Rounding
		if schemaVersion != "1.0" || document.SchemaVersion != schemaVersion {
			return nil, errors.New("tax rule document schema version is unsupported")
		}
		if err := rule.Validate(); err != nil {
			return nil, err
		}
		result = append(result, rule)
	}
	return result, rows.Err()
}
func (r *PostgresRuleRepository) SaveEstimate(ctx context.Context, userID, ruleID uuid.UUID, taxYear int, snapshot, checksum, document []byte, completeness string, now time.Time) (uuid.UUID, error) {
	id := uuid.New()
	_, err := r.pool.Exec(ctx, `INSERT INTO tax_estimates(id,user_id,rule_set_id,tax_year,input_snapshot,input_checksum,result_document,completeness,calculated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, userID, ruleID, taxYear, snapshot, checksum, document, completeness, now)
	return id, err
}
