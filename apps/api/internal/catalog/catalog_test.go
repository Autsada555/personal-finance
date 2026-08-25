package catalog

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryStore struct{ items map[uuid.UUID]Category }

func (m *memoryStore) Create(_ context.Context, item Category) error {
	m.items[item.ID] = item
	return nil
}
func (m *memoryStore) List(_ context.Context, userID uuid.UUID, include bool) ([]Category, error) {
	result := []Category{}
	for _, item := range m.items {
		if item.UserID == userID && (include || !item.Archived) {
			result = append(result, item)
		}
	}
	return result, nil
}
func (m *memoryStore) Get(_ context.Context, userID, id uuid.UUID) (Category, error) {
	item, ok := m.items[id]
	if !ok || item.UserID != userID {
		return Category{}, ErrNotFound
	}
	return item, nil
}
func (m *memoryStore) Archive(_ context.Context, userID, id uuid.UUID, _ time.Time) error {
	item, err := m.Get(context.Background(), userID, id)
	if err != nil {
		return err
	}
	item.Archived = true
	m.items[id] = item
	return nil
}

func TestParentMustBelongToUserAndHaveCompatibleKind(t *testing.T) {
	owner, other := uuid.New(), uuid.New()
	parent := Category{ID: uuid.New(), UserID: owner, Kind: "expense", Name: "Home"}
	store := &memoryStore{items: map[uuid.UUID]Category{parent.ID: parent}}
	service := NewService(store)
	if _, err := service.Create(context.Background(), other, CreateInput{ParentID: parent.ID.String(), Kind: "expense", Name: "Rent"}); err != ErrNotFound {
		t.Fatalf("cross-user parent error = %v", err)
	}
	if _, err := service.Create(context.Background(), owner, CreateInput{ParentID: parent.ID.String(), Kind: "income", Name: "Salary"}); err == nil {
		t.Fatal("incompatible child kind accepted")
	}
	if _, err := service.Create(context.Background(), owner, CreateInput{ParentID: parent.ID.String(), Kind: "expense", Name: "Rent"}); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltInCategoryCannotBeArchived(t *testing.T) {
	userID := uuid.New()
	item := Category{ID: uuid.New(), UserID: userID, Kind: "expense", Name: "Food", BuiltIn: true}
	service := NewService(&memoryStore{items: map[uuid.UUID]Category{item.ID: item}})
	if err := service.Archive(context.Background(), userID, item.ID); err == nil {
		t.Fatal("built-in category was archived")
	}
}
