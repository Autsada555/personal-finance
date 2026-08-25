package catalog

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("category not found")

type Category struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"-"`
	ParentID  *uuid.UUID `json:"parent_id,omitempty"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Icon      string     `json:"icon,omitempty"`
	Group     string     `json:"group,omitempty"`
	BuiltIn   bool       `json:"is_builtin"`
	Archived  bool       `json:"is_archived"`
	CreatedAt time.Time  `json:"created_at"`
}

type Store interface {
	Create(context.Context, Category) error
	List(context.Context, uuid.UUID, bool) ([]Category, error)
	Get(context.Context, uuid.UUID, uuid.UUID) (Category, error)
	Archive(context.Context, uuid.UUID, uuid.UUID, time.Time) error
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) Service { return Service{store: store, now: time.Now} }

type CreateInput struct {
	ParentID string `json:"parent_id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Group    string `json:"group"`
}

func (s Service) Create(ctx context.Context, userID uuid.UUID, input CreateInput) (Category, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Kind = strings.TrimSpace(input.Kind)
	if len(input.Name) < 1 || len(input.Name) > 80 {
		return Category{}, errors.New("category name must contain between 1 and 80 characters")
	}
	if input.Kind != "income" && input.Kind != "expense" && input.Kind != "both" {
		return Category{}, errors.New("category kind must be income, expense, or both")
	}
	category := Category{ID: uuid.New(), UserID: userID, Kind: input.Kind, Name: input.Name, Icon: strings.TrimSpace(input.Icon), Group: strings.TrimSpace(input.Group), CreatedAt: s.now().UTC()}
	if input.ParentID != "" {
		parentID, err := uuid.Parse(input.ParentID)
		if err != nil {
			return Category{}, errors.New("parent category ID is invalid")
		}
		parent, err := s.store.Get(ctx, userID, parentID)
		if err != nil {
			return Category{}, err
		}
		if parent.Archived || (parent.Kind != "both" && input.Kind != parent.Kind) {
			return Category{}, errors.New("parent category is incompatible or archived")
		}
		category.ParentID = &parentID
	}
	if err := s.store.Create(ctx, category); err != nil {
		return Category{}, err
	}
	return category, nil
}

func (s Service) List(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Category, error) {
	return s.store.List(ctx, userID, includeArchived)
}

func (s Service) Archive(ctx context.Context, userID, categoryID uuid.UUID) error {
	category, err := s.store.Get(ctx, userID, categoryID)
	if err != nil {
		return err
	}
	if category.BuiltIn {
		return errors.New("built-in categories cannot be archived")
	}
	return s.store.Archive(ctx, userID, categoryID, s.now().UTC())
}

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

func (s *PostgresStore) Create(ctx context.Context, category Category) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO categories (id,user_id,parent_id,kind,name,icon,category_group,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8,$8)`, category.ID, category.UserID, category.ParentID, category.Kind, category.Name, category.Icon, category.Group, category.CreatedAt)
	return err
}

func (s *PostgresStore) List(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Category, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,parent_id,kind,name,COALESCE(icon,''),COALESCE(category_group,''),is_builtin,is_archived,created_at FROM categories WHERE user_id=$1 AND ($2 OR NOT is_archived) ORDER BY kind,name,id`, userID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Category, 0)
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, category)
	}
	return result, rows.Err()
}

func (s *PostgresStore) Get(ctx context.Context, userID, categoryID uuid.UUID) (Category, error) {
	category, err := scanCategory(s.pool.QueryRow(ctx, `SELECT id,user_id,parent_id,kind,name,COALESCE(icon,''),COALESCE(category_group,''),is_builtin,is_archived,created_at FROM categories WHERE user_id=$1 AND id=$2`, userID, categoryID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	return category, err
}

func (s *PostgresStore) Archive(ctx context.Context, userID, categoryID uuid.UUID, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE categories SET is_archived=true,updated_at=$1 WHERE user_id=$2 AND id=$3 AND NOT is_builtin AND NOT is_archived`, now, userID, categoryID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanCategory(row scanner) (Category, error) {
	var category Category
	err := row.Scan(&category.ID, &category.UserID, &category.ParentID, &category.Kind, &category.Name, &category.Icon, &category.Group, &category.BuiltIn, &category.Archived, &category.CreatedAt)
	return category, err
}
