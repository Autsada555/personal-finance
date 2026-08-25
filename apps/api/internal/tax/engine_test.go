package tax

import (
	"errors"
	"testing"
	"time"
)

func str(value string) *string { return &value }

func demoRuleSet() RuleSet {
	verifiedAt := time.Date(2098, 12, 2, 0, 0, 0, 0, time.UTC)
	return RuleSet{
		ID: "demo", CountryCode: "ZZ", AuthorityCode: "DEMO", TaxRegime: "personal_income", ResidencyClass: "resident",
		TaxYear: 2099, SchemaVersion: "1.0", SemanticVersion: "1.0.0", Status: "active", Currency: "ZZD",
		EffectiveFrom: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), EffectiveTo: time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC),
		VerifiedAt: &verifiedAt, VerifiedBy: "reviewer", ContentChecksum: "sha256:demo",
		Sources:     []Source{{Title: "Fictional source", Publisher: "Demo", URL: "https://invalid.example", Locator: "demo", Checksum: "sha256:source"}},
		IncomeCodes: []string{"EMPLOYMENT"}, WithholdingCodes: []string{"EMPLOYMENT_WITHHOLDING"},
		ExpenseRules: []RateWithCapRule{{Code: "EMPLOYMENT_EXPENSE", IncomeCode: "EMPLOYMENT", Rate: "0.10", Cap: "1000"}},
		Allowances:   []FixedRule{{Code: "PERSONAL", Amount: "500"}}, DeductionCaps: map[string]string{"DEMO": "1000"},
		Brackets:             []Bracket{{LowerInclusive: "0", UpperExclusive: str("10000"), Rate: "0"}, {LowerInclusive: "10000", UpperExclusive: nil, Rate: "0.10"}},
		NonRefundableCredits: map[string]string{"DEMO_CREDIT": "100"},
		Rounding:             RoundingRule{FinalScale: 2, Mode: "half_even"},
	}
}

func TestUnknownTaxClassificationIsRejected(t *testing.T) {
	if _, err := Calculate(demoRuleSet(), Input{Income: map[string]string{"UNMAPPED": "100"}}); err == nil {
		t.Fatal("unknown income classification was accepted")
	}
	if _, err := Calculate(demoRuleSet(), Input{Withholding: map[string]string{"UNMAPPED": "1"}}); err == nil {
		t.Fatal("unknown withholding classification was accepted")
	}
	if _, err := Calculate(demoRuleSet(), Input{Deductions: map[string]string{"UNMAPPED": "1"}}); err == nil {
		t.Fatal("unknown deduction classification was accepted")
	}
}

func TestConfiguredRoundingIsAppliedPerBracket(t *testing.T) {
	ruleSet := demoRuleSet()
	ruleSet.Brackets = []Bracket{{LowerInclusive: "0", UpperExclusive: nil, Rate: "0.333"}}
	ruleSet.ExpenseRules = nil
	ruleSet.Allowances = nil
	ruleSet.Rounding = RoundingRule{FinalScale: 2, Mode: "half_even"}
	result, err := Calculate(ruleSet, Input{Income: map[string]string{"EMPLOYMENT": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.TaxBeforeCredits != "0.33" || result.EstimatedSettlement != "0.33" || result.RoundingMode != "half_even" || result.RoundingScale != 2 {
		t.Fatalf("unexpected rounded result: %+v", result)
	}
}

func TestDemoProgressiveCalculation(t *testing.T) {
	result, err := Calculate(demoRuleSet(), Input{
		Income: map[string]string{"EMPLOYMENT": "20000"}, NonRefundableCredits: map[string]string{"DEMO_CREDIT": "100"},
		Withholding: map[string]string{"EMPLOYMENT_WITHHOLDING": "300"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.TaxableIncome != "18500" || result.TaxBeforeCredits != "850" || result.EstimatedSettlement != "450" || result.EffectiveTaxRate == nil || *result.EffectiveTaxRate != "3.75" {
		t.Fatalf("unexpected calculation: %+v", result)
	}
}

func TestBracketBoundaries(t *testing.T) {
	ruleSet := demoRuleSet()
	for input, expected := range map[string]string{"11500": "0", "11501": "0.1", "21500": "1000"} {
		result, err := Calculate(ruleSet, Input{Income: map[string]string{"EMPLOYMENT": input}})
		if err != nil {
			t.Fatal(err)
		}
		if result.TaxBeforeCredits != expected {
			t.Fatalf("income %s tax = %s, want %s", input, result.TaxBeforeCredits, expected)
		}
	}
}

func TestZeroIncomeHasNoEffectiveRate(t *testing.T) {
	result, err := Calculate(demoRuleSet(), Input{})
	if err != nil {
		t.Fatal(err)
	}
	if result.EffectiveTaxRate != nil || result.TaxableIncome != "0" {
		t.Fatalf("unexpected zero-income result: %+v", result)
	}
}

func TestDeductionCap(t *testing.T) {
	result, err := Calculate(demoRuleSet(), Input{Income: map[string]string{"EMPLOYMENT": "20000"}, Deductions: map[string]string{"DEMO": "1500"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.AllowedDeductions != "1000" || result.TaxableIncome != "17500" {
		t.Fatalf("unexpected capped deduction: %+v", result)
	}
}

func TestInvalidAndUnverifiedRulesAreRejected(t *testing.T) {
	ruleSet := demoRuleSet()
	ruleSet.Brackets[1].LowerInclusive = "9000"
	if _, err := Calculate(ruleSet, Input{}); !errors.Is(err, ErrInvalidRuleSet) {
		t.Fatalf("error = %v, want invalid rule set", err)
	}
	ruleSet = demoRuleSet()
	ruleSet.Status = "draft"
	if _, err := Select([]RuleSet{ruleSet}, Selection{CountryCode: "ZZ", AuthorityCode: "DEMO", TaxRegime: "personal_income", ResidencyClass: "resident", TaxYear: 2099}); !errors.Is(err, ErrNoRuleSet) {
		t.Fatalf("error = %v, want no active rule set", err)
	}
}

func TestSelectionUsesNumericSemanticVersionOrdering(t *testing.T) {
	older := demoRuleSet()
	older.ID = "older"
	older.SemanticVersion = "1.9.0"
	newer := demoRuleSet()
	newer.ID = "newer"
	newer.SemanticVersion = "1.10.0"
	selected, err := Select([]RuleSet{older, newer}, Selection{CountryCode: "ZZ", AuthorityCode: "DEMO", TaxRegime: "personal_income", ResidencyClass: "resident", TaxYear: 2099})
	if err != nil {
		t.Fatal(err)
	}
	if selected.ID != "newer" {
		t.Fatalf("selected version %s (%s)", selected.ID, selected.SemanticVersion)
	}
}
