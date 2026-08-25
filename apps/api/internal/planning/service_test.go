package planning

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryStore struct {
	owned         map[Resource]map[uuid.UUID]uuid.UUID
	budgets       []Budget
	goals         []Goal
	contributions []GoalContribution
	bills         []Bill
	subscriptions []Subscription
	debts         []Debt
	payments      []DebtPayment
	assets        []Asset
}

func (m *memoryStore) Owns(_ context.Context, userID uuid.UUID, r Resource, id uuid.UUID) (bool, error) {
	return m.owned[r][id] == userID, nil
}
func (m *memoryStore) CreateBudget(_ context.Context, v Budget) error {
	m.budgets = append(m.budgets, v)
	return nil
}
func (m *memoryStore) ListBudgets(context.Context, uuid.UUID) ([]Budget, error) {
	return m.budgets, nil
}
func (m *memoryStore) CreateGoal(_ context.Context, v Goal) error {
	m.goals = append(m.goals, v)
	return nil
}
func (m *memoryStore) ListGoals(context.Context, uuid.UUID) ([]Goal, error) { return m.goals, nil }
func (m *memoryStore) CreateGoalContribution(_ context.Context, v GoalContribution) error {
	m.contributions = append(m.contributions, v)
	return nil
}
func (m *memoryStore) CreateBill(_ context.Context, v Bill) error {
	m.bills = append(m.bills, v)
	return nil
}
func (m *memoryStore) ListBills(context.Context, uuid.UUID) ([]Bill, error) { return m.bills, nil }
func (m *memoryStore) MarkBillPaid(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error {
	return nil
}
func (m *memoryStore) CreateSubscription(_ context.Context, v Subscription) error {
	m.subscriptions = append(m.subscriptions, v)
	return nil
}
func (m *memoryStore) ListSubscriptions(context.Context, uuid.UUID) ([]Subscription, error) {
	return m.subscriptions, nil
}
func (m *memoryStore) CreateDebt(_ context.Context, v Debt) error {
	m.debts = append(m.debts, v)
	return nil
}
func (m *memoryStore) ListDebts(context.Context, uuid.UUID) ([]Debt, error) { return m.debts, nil }
func (m *memoryStore) CreateDebtPayment(_ context.Context, v DebtPayment) error {
	m.payments = append(m.payments, v)
	return nil
}
func (m *memoryStore) CreateAsset(_ context.Context, v Asset) error {
	m.assets = append(m.assets, v)
	return nil
}
func (m *memoryStore) ListAssets(context.Context, uuid.UUID) ([]Asset, error) { return m.assets, nil }
func newMemoryStore() *memoryStore {
	return &memoryStore{owned: map[Resource]map[uuid.UUID]uuid.UUID{ResourceAccount: {}, ResourceCategory: {}, ResourceTransaction: {}, ResourceGoal: {}, ResourceDebt: {}}}
}

func TestBudgetRejectsCrossUserCategoryAndInvalidRange(t *testing.T) {
	store := newMemoryStore()
	owner, attacker := uuid.New(), uuid.New()
	categoryID := uuid.New()
	store.owned[ResourceCategory][categoryID] = owner
	service := NewService(store)
	input := BudgetInput{Name: "Food", Amount: "6000.00", Currency: "THB", PeriodType: "monthly", StartDate: "2026-08-01", EndDate: "2026-08-31", RolloverMode: "none", AlertThreshold: "80", CategoryID: categoryID.String()}
	if _, err := service.CreateBudget(context.Background(), attacker, input); err != ErrNotFound {
		t.Fatalf("cross-user category error=%v", err)
	}
	input.CategoryID = ""
	input.EndDate = "2026-07-31"
	if _, err := service.CreateBudget(context.Background(), owner, input); err == nil {
		t.Fatal("invalid range accepted")
	}
}
func TestDebtPaymentAllocationMustEqualTotal(t *testing.T) {
	store := newMemoryStore()
	userID, debtID := uuid.New(), uuid.New()
	store.owned[ResourceDebt][debtID] = userID
	service := NewService(store)
	_, err := service.PayDebt(context.Background(), userID, debtID.String(), DebtPaymentInput{TotalAmount: "1000", PrincipalAmount: "800", InterestAmount: "150", FeeAmount: "40", PaymentDate: "2026-08-24", AllocationKnown: true, Currency: "THB"})
	if err == nil {
		t.Fatal("mismatched allocation accepted")
	}
	payment, err := service.PayDebt(context.Background(), userID, debtID.String(), DebtPaymentInput{TotalAmount: "1000", PrincipalAmount: "800", InterestAmount: "150", FeeAmount: "50", PaymentDate: "2026-08-24", AllocationKnown: true, Currency: "THB"})
	if err != nil || payment.PrincipalAmount == nil {
		t.Fatalf("valid allocation rejected: %v", err)
	}
}
func TestGoalContributionMustBeNonZeroAndOwned(t *testing.T) {
	store := newMemoryStore()
	userID, goalID := uuid.New(), uuid.New()
	store.owned[ResourceGoal][goalID] = userID
	service := NewService(store)
	if _, err := service.ContributeGoal(context.Background(), userID, goalID.String(), ContributionInput{Amount: "0", Currency: "THB", Date: "2026-08-24"}); err == nil {
		t.Fatal("zero contribution accepted")
	}
	if _, err := service.ContributeGoal(context.Background(), uuid.New(), goalID.String(), ContributionInput{Amount: "100", Currency: "THB", Date: "2026-08-24"}); err != ErrNotFound {
		t.Fatalf("cross-user goal error=%v", err)
	}
}
