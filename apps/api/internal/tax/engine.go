package tax

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrInvalidRuleSet = errors.New("tax rule set is invalid")
	ErrNoRuleSet      = errors.New("no verified tax rule set is available")
)

type RuleSet struct {
	ID                   string
	CountryCode          string
	AuthorityCode        string
	TaxRegime            string
	ResidencyClass       string
	FilingStatus         string
	TaxYear              int
	SchemaVersion        string
	SemanticVersion      string
	Status               string
	Currency             string
	EffectiveFrom        time.Time
	EffectiveTo          time.Time
	VerifiedAt           *time.Time
	VerifiedBy           string
	ContentChecksum      string
	Sources              []Source
	IncomeCodes          []string
	WithholdingCodes     []string
	ExpenseRules         []RateWithCapRule
	Allowances           []FixedRule
	DeductionCaps        map[string]string
	Brackets             []Bracket
	NonRefundableCredits map[string]string
	RefundableCredits    map[string]string
	Rounding             RoundingRule
}

type Source struct {
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	URL       string `json:"url"`
	Locator   string `json:"locator"`
	Checksum  string `json:"checksum"`
}

type RateWithCapRule struct {
	Code       string `json:"code"`
	IncomeCode string `json:"income_code"`
	Rate       string `json:"rate"`
	Cap        string `json:"cap"`
}

type FixedRule struct {
	Code   string `json:"code"`
	Amount string `json:"amount"`
}

type Bracket struct {
	LowerInclusive string  `json:"lower_inclusive"`
	UpperExclusive *string `json:"upper_exclusive"`
	Rate           string  `json:"rate"`
}

type RoundingRule struct {
	FinalScale int32  `json:"final_scale"`
	Mode       string `json:"mode"`
}

type Input struct {
	Income               map[string]string `json:"income"`
	Deductions           map[string]string `json:"deductions"`
	NonRefundableCredits map[string]string `json:"non_refundable_credits"`
	RefundableCredits    map[string]string `json:"refundable_credits"`
	Withholding          map[string]string `json:"withholding"`
}

type BracketResult struct {
	Lower         string `json:"lower_inclusive"`
	Upper         string `json:"upper_exclusive,omitempty"`
	Rate          string `json:"rate"`
	TaxableAmount string `json:"taxable_amount"`
	Tax           string `json:"tax"`
}

type Result struct {
	RuleSetID                    string          `json:"rule_set_id"`
	Jurisdiction                 string          `json:"jurisdiction"`
	TaxRegime                    string          `json:"tax_regime"`
	ResidencyClass               string          `json:"residency_class"`
	FilingStatus                 string          `json:"filing_status,omitempty"`
	TaxYear                      int             `json:"tax_year"`
	SchemaVersion                string          `json:"schema_version"`
	RuleVersion                  string          `json:"rule_version"`
	RuleStatus                   string          `json:"rule_status"`
	ContentChecksum              string          `json:"content_checksum"`
	Currency                     string          `json:"currency_code"`
	LastVerifiedDate             string          `json:"last_verified_date"`
	AssessableIncome             string          `json:"assessable_income"`
	AllowedExpenses              string          `json:"allowed_expenses"`
	Allowances                   string          `json:"allowances"`
	AllowedDeductions            string          `json:"allowed_deductions"`
	TaxableIncome                string          `json:"taxable_income"`
	TaxByBracket                 []BracketResult `json:"tax_by_bracket"`
	TaxBeforeCredits             string          `json:"tax_before_credits"`
	NonRefundableCreditUsed      string          `json:"non_refundable_credit_used"`
	TaxAfterNonRefundableCredits string          `json:"tax_after_non_refundable_credits"`
	RefundableCredits            string          `json:"refundable_credits"`
	EligibleWithholding          string          `json:"eligible_withholding"`
	EstimatedSettlement          string          `json:"estimated_settlement"`
	EffectiveTaxRate             *string         `json:"effective_tax_rate"`
	RoundingMode                 string          `json:"rounding_mode"`
	RoundingScale                int32           `json:"rounding_scale"`
	Disclaimer                   string          `json:"disclaimer"`
}

const DisclaimerTH = "ผลการคำนวณเป็นเพียงการประมาณการ ไม่ถือเป็นคำแนะนำทางภาษี กฎหมาย หรือการเงินจากผู้เชี่ยวชาญ โปรดตรวจสอบข้อมูลกับหน่วยงานหรือผู้เชี่ยวชาญที่เกี่ยวข้องก่อนยื่นภาษีจริง"

func (r RuleSet) Validate() error {
	if len(r.CountryCode) != 2 || r.AuthorityCode == "" || r.TaxRegime == "" || r.ResidencyClass == "" || r.TaxYear < 1900 || r.Currency == "" || r.SchemaVersion != "1.0" || r.SemanticVersion == "" {
		return ErrInvalidRuleSet
	}
	if r.Status != "draft" && r.Status != "verified" && r.Status != "active" && r.Status != "retired" {
		return ErrInvalidRuleSet
	}
	if (r.Status == "verified" || r.Status == "active") && (r.VerifiedAt == nil || r.VerifiedBy == "" || len(r.Sources) == 0 || r.ContentChecksum == "") {
		return fmt.Errorf("%w: verified rule sets require sources, checksum, reviewer, and verification date", ErrInvalidRuleSet)
	}
	if _, err := parseSemanticVersion(r.SemanticVersion); err != nil {
		return fmt.Errorf("%w: semantic version must use major.minor.patch", ErrInvalidRuleSet)
	}
	if r.EffectiveFrom.IsZero() || r.EffectiveTo.IsZero() || r.EffectiveTo.Before(r.EffectiveFrom) {
		return fmt.Errorf("%w: effective period is invalid", ErrInvalidRuleSet)
	}
	for _, source := range r.Sources {
		if strings.TrimSpace(source.Title) == "" || strings.TrimSpace(source.Publisher) == "" || strings.TrimSpace(source.URL) == "" || strings.TrimSpace(source.Locator) == "" || strings.TrimSpace(source.Checksum) == "" {
			return fmt.Errorf("%w: source metadata is incomplete", ErrInvalidRuleSet)
		}
	}
	incomeCodes, err := codeSet(r.IncomeCodes, true)
	if err != nil {
		return fmt.Errorf("%w: income codes are invalid", ErrInvalidRuleSet)
	}
	if _, err := codeSet(r.WithholdingCodes, false); err != nil {
		return fmt.Errorf("%w: withholding codes are invalid", ErrInvalidRuleSet)
	}
	if len(r.Brackets) == 0 {
		return fmt.Errorf("%w: at least one bracket is required", ErrInvalidRuleSet)
	}
	if r.Rounding.FinalScale < 0 || r.Rounding.FinalScale > 8 || (r.Rounding.Mode != "half_even" && r.Rounding.Mode != "half_up" && r.Rounding.Mode != "truncate") {
		return fmt.Errorf("%w: rounding mode or scale is invalid", ErrInvalidRuleSet)
	}
	previousUpper := decimal.Zero
	for index, bracket := range r.Brackets {
		lower, err := nonNegative(bracket.LowerInclusive)
		if err != nil || !lower.Equal(previousUpper) {
			return fmt.Errorf("%w: brackets must be ordered and contiguous", ErrInvalidRuleSet)
		}
		rate, err := nonNegative(bracket.Rate)
		if err != nil || rate.GreaterThan(decimal.NewFromInt(1)) {
			return fmt.Errorf("%w: bracket rate must be between zero and one", ErrInvalidRuleSet)
		}
		if bracket.UpperExclusive == nil {
			if index != len(r.Brackets)-1 {
				return fmt.Errorf("%w: only final bracket may be open ended", ErrInvalidRuleSet)
			}
			continue
		}
		upper, err := nonNegative(*bracket.UpperExclusive)
		if err != nil || !upper.GreaterThan(lower) {
			return fmt.Errorf("%w: bracket upper bound is invalid", ErrInvalidRuleSet)
		}
		previousUpper = upper
	}
	if r.Brackets[len(r.Brackets)-1].UpperExclusive != nil {
		return fmt.Errorf("%w: final bracket must be open ended", ErrInvalidRuleSet)
	}
	expenseCodes := map[string]struct{}{}
	for _, rule := range r.ExpenseRules {
		if rule.Code == "" || rule.IncomeCode == "" {
			return ErrInvalidRuleSet
		}
		if _, exists := expenseCodes[rule.Code]; exists {
			return fmt.Errorf("%w: duplicate expense code", ErrInvalidRuleSet)
		}
		expenseCodes[rule.Code] = struct{}{}
		if _, exists := incomeCodes[rule.IncomeCode]; !exists {
			return fmt.Errorf("%w: expense rule references unknown income code", ErrInvalidRuleSet)
		}
		rate, rateErr := nonNegative(rule.Rate)
		_, capErr := nonNegative(rule.Cap)
		if rateErr != nil || capErr != nil || rate.GreaterThan(decimal.NewFromInt(1)) {
			return ErrInvalidRuleSet
		}
	}
	allowanceCodes := map[string]struct{}{}
	for _, allowance := range r.Allowances {
		if allowance.Code == "" {
			return ErrInvalidRuleSet
		}
		if _, exists := allowanceCodes[allowance.Code]; exists {
			return fmt.Errorf("%w: duplicate allowance code", ErrInvalidRuleSet)
		}
		allowanceCodes[allowance.Code] = struct{}{}
		if _, err := nonNegative(allowance.Amount); err != nil {
			return ErrInvalidRuleSet
		}
	}
	for _, caps := range []map[string]string{r.DeductionCaps, r.NonRefundableCredits, r.RefundableCredits} {
		for code, raw := range caps {
			if strings.TrimSpace(code) == "" {
				return ErrInvalidRuleSet
			}
			if _, err := nonNegative(raw); err != nil {
				return ErrInvalidRuleSet
			}
		}
	}
	return nil
}

type Selection struct {
	CountryCode    string `json:"country_code"`
	AuthorityCode  string `json:"authority_code"`
	TaxRegime      string `json:"tax_regime"`
	ResidencyClass string `json:"residency_class"`
	FilingStatus   string `json:"filing_status"`
	TaxYear        int    `json:"tax_year"`
	PinnedVersion  string `json:"pinned_version"`
}

func Select(ruleSets []RuleSet, selection Selection) (RuleSet, error) {
	var candidates []RuleSet
	for _, ruleSet := range ruleSets {
		if ruleSet.Status != "active" || ruleSet.CountryCode != selection.CountryCode || ruleSet.AuthorityCode != selection.AuthorityCode ||
			ruleSet.TaxRegime != selection.TaxRegime || ruleSet.ResidencyClass != selection.ResidencyClass || ruleSet.FilingStatus != selection.FilingStatus || ruleSet.TaxYear != selection.TaxYear {
			continue
		}
		if selection.PinnedVersion != "" && ruleSet.SemanticVersion != selection.PinnedVersion {
			continue
		}
		candidates = append(candidates, ruleSet)
	}
	if len(candidates) == 0 {
		return RuleSet{}, ErrNoRuleSet
	}
	for _, candidate := range candidates {
		if err := candidate.Validate(); err != nil {
			return RuleSet{}, err
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, _ := parseSemanticVersion(candidates[i].SemanticVersion)
		right, _ := parseSemanticVersion(candidates[j].SemanticVersion)
		return compareSemanticVersion(left, right) > 0
	})
	if selection.PinnedVersion == "" && len(candidates) > 1 && compareSemanticVersion(mustSemanticVersion(candidates[0].SemanticVersion), mustSemanticVersion(candidates[1].SemanticVersion)) == 0 {
		return RuleSet{}, errors.New("tax rule selection is ambiguous")
	}
	return candidates[0], nil
}

func parseSemanticVersion(raw string) ([3]int, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return [3]int{}, errors.New("semantic version is invalid")
	}
	var parsed [3]int
	for index, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return [3]int{}, errors.New("semantic version is invalid")
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return [3]int{}, errors.New("semantic version is invalid")
		}
		parsed[index] = value
	}
	return parsed, nil
}

func mustSemanticVersion(raw string) [3]int {
	value, _ := parseSemanticVersion(raw)
	return value
}

func compareSemanticVersion(left, right [3]int) int {
	for index := range left {
		if left[index] < right[index] {
			return -1
		}
		if left[index] > right[index] {
			return 1
		}
	}
	return 0
}

func Calculate(ruleSet RuleSet, input Input) (Result, error) {
	if err := ruleSet.Validate(); err != nil {
		return Result{}, err
	}
	if err := requireKnownCodes(input.Income, ruleSet.IncomeCodes); err != nil {
		return Result{}, err
	}
	income, err := sumMap(input.Income)
	if err != nil {
		return Result{}, err
	}
	allowedExpenses := decimal.Zero
	for _, rule := range ruleSet.ExpenseRules {
		basis, err := amountFromMap(input.Income, rule.IncomeCode)
		if err != nil {
			return Result{}, err
		}
		rate, _ := decimal.NewFromString(rule.Rate)
		cap, _ := decimal.NewFromString(rule.Cap)
		allowedExpenses = allowedExpenses.Add(decimal.Min(basis.Mul(rate), cap))
	}
	netAssessable := decimal.Max(income.Sub(allowedExpenses), decimal.Zero)
	allowances := decimal.Zero
	for _, allowance := range ruleSet.Allowances {
		amount, parseErr := nonNegative(allowance.Amount)
		if parseErr != nil {
			return Result{}, ErrInvalidRuleSet
		}
		allowances = allowances.Add(amount)
	}
	allowedDeductions := decimal.Zero
	for code, raw := range input.Deductions {
		claimed, parseErr := nonNegative(raw)
		if parseErr != nil {
			return Result{}, fmt.Errorf("deduction %s: %w", code, parseErr)
		}
		capRaw, configured := ruleSet.DeductionCaps[code]
		if !configured {
			return Result{}, fmt.Errorf("deduction %s is not configured", code)
		}
		cap, _ := nonNegative(capRaw)
		allowedDeductions = allowedDeductions.Add(decimal.Min(claimed, cap))
	}
	taxableIncome := decimal.Max(netAssessable.Sub(allowances).Sub(allowedDeductions), decimal.Zero)
	bracketResults, taxBeforeCredits := calculateBrackets(ruleSet.Brackets, taxableIncome, ruleSet.Rounding)
	nonRefundableClaims, err := cappedClaims(input.NonRefundableCredits, ruleSet.NonRefundableCredits)
	if err != nil {
		return Result{}, err
	}
	nonRefundableUsed := applyRounding(decimal.Min(nonRefundableClaims, taxBeforeCredits), ruleSet.Rounding)
	taxAfterCredits := applyRounding(taxBeforeCredits.Sub(nonRefundableUsed), ruleSet.Rounding)
	refundable, err := cappedClaims(input.RefundableCredits, ruleSet.RefundableCredits)
	if err != nil {
		return Result{}, err
	}
	if err := requireKnownCodes(input.Withholding, ruleSet.WithholdingCodes); err != nil {
		return Result{}, err
	}
	withholding, err := sumMap(input.Withholding)
	if err != nil {
		return Result{}, err
	}
	refundable = applyRounding(refundable, ruleSet.Rounding)
	withholding = applyRounding(withholding, ruleSet.Rounding)
	settlement := applyRounding(taxAfterCredits.Sub(refundable).Sub(withholding), ruleSet.Rounding)
	var effectiveRate *string
	if income.IsPositive() {
		value := taxAfterCredits.Div(income).Mul(decimal.NewFromInt(100)).String()
		effectiveRate = &value
	}
	verified := ""
	if ruleSet.VerifiedAt != nil {
		verified = ruleSet.VerifiedAt.Format("2006-01-02")
	}
	return Result{
		RuleSetID: ruleSet.ID, Jurisdiction: ruleSet.CountryCode + ":" + ruleSet.AuthorityCode,
		TaxRegime: ruleSet.TaxRegime, ResidencyClass: ruleSet.ResidencyClass, FilingStatus: ruleSet.FilingStatus,
		TaxYear: ruleSet.TaxYear, SchemaVersion: ruleSet.SchemaVersion, RuleVersion: ruleSet.SemanticVersion,
		RuleStatus: ruleSet.Status, ContentChecksum: ruleSet.ContentChecksum, Currency: ruleSet.Currency,
		LastVerifiedDate: verified, AssessableIncome: income.String(),
		AllowedExpenses: allowedExpenses.String(), Allowances: allowances.String(), AllowedDeductions: allowedDeductions.String(),
		TaxableIncome: taxableIncome.String(), TaxByBracket: bracketResults, TaxBeforeCredits: taxBeforeCredits.String(),
		NonRefundableCreditUsed: nonRefundableUsed.String(), TaxAfterNonRefundableCredits: taxAfterCredits.String(),
		RefundableCredits: refundable.String(), EligibleWithholding: withholding.String(), EstimatedSettlement: settlement.String(),
		EffectiveTaxRate: effectiveRate, RoundingMode: ruleSet.Rounding.Mode, RoundingScale: ruleSet.Rounding.FinalScale, Disclaimer: DisclaimerTH,
	}, nil
}

func calculateBrackets(brackets []Bracket, taxableIncome decimal.Decimal, rounding RoundingRule) ([]BracketResult, decimal.Decimal) {
	results := make([]BracketResult, 0, len(brackets))
	total := decimal.Zero
	for _, bracket := range brackets {
		lower, _ := decimal.NewFromString(bracket.LowerInclusive)
		rate, _ := decimal.NewFromString(bracket.Rate)
		slice := decimal.Max(taxableIncome.Sub(lower), decimal.Zero)
		upperText := ""
		if bracket.UpperExclusive != nil {
			upper, _ := decimal.NewFromString(*bracket.UpperExclusive)
			slice = decimal.Min(slice, upper.Sub(lower))
			upperText = upper.String()
		}
		tax := applyRounding(slice.Mul(rate), rounding)
		total = total.Add(tax)
		results = append(results, BracketResult{Lower: lower.String(), Upper: upperText, Rate: rate.String(), TaxableAmount: slice.String(), Tax: tax.String()})
	}
	return results, total
}

func applyRounding(value decimal.Decimal, rule RoundingRule) decimal.Decimal {
	switch rule.Mode {
	case "half_even":
		return value.RoundBank(rule.FinalScale)
	case "half_up":
		return value.Round(rule.FinalScale)
	case "truncate":
		return value.Truncate(rule.FinalScale)
	default:
		return value
	}
}

func sumMap(values map[string]string) (decimal.Decimal, error) {
	total := decimal.Zero
	for code, raw := range values {
		value, err := nonNegative(raw)
		if err != nil {
			return decimal.Zero, fmt.Errorf("%s: %w", code, err)
		}
		total = total.Add(value)
	}
	return total, nil
}

func amountFromMap(values map[string]string, key string) (decimal.Decimal, error) {
	value, exists := values[key]
	if !exists {
		return decimal.Zero, nil
	}
	return nonNegative(value)
}

func cappedClaims(claims, caps map[string]string) (decimal.Decimal, error) {
	total := decimal.Zero
	for code, raw := range claims {
		claim, err := nonNegative(raw)
		if err != nil {
			return decimal.Zero, err
		}
		capRaw, exists := caps[code]
		if !exists {
			return decimal.Zero, fmt.Errorf("claim %s is not configured", code)
		}
		cap, err := nonNegative(capRaw)
		if err != nil {
			return decimal.Zero, ErrInvalidRuleSet
		}
		total = total.Add(decimal.Min(claim, cap))
	}
	return total, nil
}

func codeSet(codes []string, required bool) (map[string]struct{}, error) {
	if required && len(codes) == 0 {
		return nil, errors.New("at least one code is required")
	}
	result := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		if strings.TrimSpace(code) == "" {
			return nil, errors.New("code is empty")
		}
		if _, exists := result[code]; exists {
			return nil, errors.New("code is duplicated")
		}
		result[code] = struct{}{}
	}
	return result, nil
}

func requireKnownCodes(values map[string]string, configured []string) error {
	allowed, err := codeSet(configured, false)
	if err != nil {
		return ErrInvalidRuleSet
	}
	for code := range values {
		if _, exists := allowed[code]; !exists {
			return fmt.Errorf("classification %s is not configured", code)
		}
	}
	return nil
}

func nonNegative(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(raw)
	if err != nil || value.IsNegative() {
		return decimal.Zero, errors.New("amount must be a non-negative decimal string")
	}
	return value, nil
}
