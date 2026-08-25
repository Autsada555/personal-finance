package tax

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryRuleRepository struct {
	rules []RuleSet
	saved int
}

func (m *memoryRuleRepository) ListActive(context.Context) ([]RuleSet, error) { return m.rules, nil }
func (m *memoryRuleRepository) SaveEstimate(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ int, _, _, _ []byte, _ string, _ time.Time) (uuid.UUID, error) {
	m.saved++
	return uuid.New(), nil
}
func TestEstimateServiceSelectsConfiguredRuleAndPersistsSnapshot(t *testing.T) {
	verified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper := "10000"
	rule := RuleSet{ID: uuid.New().String(), CountryCode: "ZZ", AuthorityCode: "DEMO", TaxRegime: "personal", ResidencyClass: "resident", TaxYear: 2099, SchemaVersion: "1.0", SemanticVersion: "1.0.0", Status: "active", Currency: "THB", EffectiveFrom: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), EffectiveTo: time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC), VerifiedAt: &verified, VerifiedBy: "reviewer", ContentChecksum: "abc", Sources: []Source{{Title: "fictional", Publisher: "demo", URL: "https://invalid.example", Locator: "demo", Checksum: "sha256:demo"}}, IncomeCodes: []string{"salary"}, Brackets: []Bracket{{LowerInclusive: "0", UpperExclusive: &upper, Rate: "0"}, {LowerInclusive: "10000", Rate: "0.1"}}, Rounding: RoundingRule{FinalScale: 2, Mode: "half_even"}}
	repository := &memoryRuleRepository{rules: []RuleSet{rule}}
	service := NewEstimateService(repository)
	estimate, err := service.Calculate(context.Background(), uuid.New(), EstimateRequest{Selection: Selection{CountryCode: "ZZ", AuthorityCode: "DEMO", TaxRegime: "personal", ResidencyClass: "resident", TaxYear: 2099}, Input: Input{Income: map[string]string{"salary": "20000"}}, Completeness: "complete"})
	if err != nil {
		t.Fatal(err)
	}
	if estimate.Result.EstimatedSettlement != "1000" || repository.saved != 1 {
		t.Fatalf("unexpected estimate: %+v saved=%d", estimate, repository.saved)
	}
}

func TestCompiledRuleDocumentUsesSnakeCaseVersionedShape(t *testing.T) {
	var document ruleDocument
	err := json.Unmarshal([]byte(`{"schema_version":"1.0","rounding":{"final_scale":2,"mode":"half_even"},"income_codes":["EMPLOYMENT"],"withholding_codes":["EMPLOYMENT_WITHHOLDING"],"brackets":[{"lower_inclusive":"0","upper_exclusive":"10000","rate":"0"},{"lower_inclusive":"10000","upper_exclusive":null,"rate":"0.1"}]}`), &document)
	if err != nil {
		t.Fatal(err)
	}
	if document.SchemaVersion != "1.0" || document.Rounding.Mode != "half_even" || len(document.IncomeCodes) != 1 || len(document.Brackets) != 2 || document.Brackets[0].LowerInclusive != "0" || document.Brackets[0].UpperExclusive == nil {
		t.Fatalf("unexpected compiled document: %+v", document)
	}
}
