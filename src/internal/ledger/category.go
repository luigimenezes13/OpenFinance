package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrCategoryID       = errors.New("category: invalid id")
	ErrCategoryName     = errors.New("category: invalid name")
	ErrCategoryParent   = errors.New("category: invalid parent")
	ErrCategoryNotFound = errors.New("category: not found")

	ErrRuleID        = errors.New("category: invalid rule id")
	ErrRuleKeyword   = errors.New("category: invalid keyword")
	ErrRuleNotFound  = errors.New("category: rule not found")
	ErrDuplicateRule = errors.New("category: duplicate rule")
)

// Category groups transactions. A category without ParentID is at the root.
type Category struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Name     string
	ParentID uuid.NullUUID
	Rules    []Rule
}

// Rule is a word that suggests the category of a transaction.
type Rule struct {
	ID      uuid.UUID
	Keyword string
}

// CreateCategory adds a category inside parentID, or at the root without one.
func (s *Store) CreateCategory(ctx context.Context, userID uuid.UUID, name string, parentID uuid.NullUUID) (Category, error) {
	if parentID.Valid && parentID.UUID == uuid.Nil {
		return Category{}, ErrCategoryID
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Category{}, ErrCategoryName
	}

	c := Category{ID: uuid.New(), UserID: userID, Name: name, ParentID: parentID}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)`,
		c.ID, c.UserID, c.Name, c.ParentID, time.Now())
	if err != nil {
		return Category{}, fmt.Errorf("insert category: %w", err)
	}
	return c, nil
}

// Categories returns the categories of the user by name, with their rules by
// keyword.
func (s *Store) Categories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	return s.queryCategories(ctx, `c.user_id = $1`, userID)
}

func (s *Store) category(ctx context.Context, userID, id uuid.UUID) (Category, error) {
	if id == uuid.Nil {
		return Category{}, ErrCategoryID
	}
	categories, err := s.queryCategories(ctx, `c.id = $1`, id)
	if err != nil {
		return Category{}, err
	}
	if len(categories) == 0 {
		return Category{}, ErrCategoryNotFound
	}
	if categories[0].UserID != userID {
		return Category{}, ErrForbidden
	}
	return categories[0], nil
}

// queryCategories reads one row for each rule, and one for a category without
// rules.
func (s *Store) queryCategories(ctx context.Context, where string, id uuid.UUID) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.user_id, c.name, c.parent_id, r.id, r.keyword
		FROM categories c LEFT JOIN category_rules r ON r.category_id = c.id
		WHERE `+where+`
		ORDER BY c.name, c.id, r.keyword`, id)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	defer rows.Close()

	var categories []Category
	for rows.Next() {
		var c Category
		var ruleID uuid.NullUUID
		var keyword sql.NullString
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.ParentID, &ruleID, &keyword); err != nil {
			return nil, fmt.Errorf("query categories: %w", err)
		}
		if n := len(categories); n == 0 || categories[n-1].ID != c.ID {
			categories = append(categories, c)
		}
		if ruleID.Valid {
			last := &categories[len(categories)-1]
			last.Rules = append(last.Rules, Rule{ruleID.UUID, keyword.String})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	return categories, nil
}

// RenameCategory changes the name of a category.
func (s *Store) RenameCategory(ctx context.Context, userID, id uuid.UUID, name string) (Category, error) {
	c, err := s.category(ctx, userID, id)
	if err != nil {
		return Category{}, err
	}
	c.Name = strings.TrimSpace(name)
	if c.Name == "" {
		return Category{}, ErrCategoryName
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE categories SET name = $2, updated_at = now() WHERE id = $1`, id, c.Name); err != nil {
		return Category{}, fmt.Errorf("rename category: %w", err)
	}
	return c, nil
}

// MoveCategory puts a category inside parentID, or at the root without one.
func (s *Store) MoveCategory(ctx context.Context, userID, id uuid.UUID, parentID uuid.NullUUID) (Category, error) {
	c, err := s.category(ctx, userID, id)
	if err != nil {
		return Category{}, err
	}
	if parentID.Valid && parentID.UUID == uuid.Nil {
		return Category{}, ErrCategoryID
	}
	if parentID.Valid && parentID.UUID == id {
		return Category{}, ErrCategoryParent
	}
	c.ParentID = parentID
	if _, err := s.db.ExecContext(ctx, `UPDATE categories SET parent_id = $2, updated_at = now() WHERE id = $1`, id, parentID); err != nil {
		return Category{}, fmt.Errorf("move category: %w", err)
	}
	return c, nil
}

// AddRule adds a rule, which comes last in the returned category. The same
// keyword twice in one category is ErrDuplicateRule.
func (s *Store) AddRule(ctx context.Context, userID, categoryID uuid.UUID, keyword string) (Category, error) {
	c, err := s.category(ctx, userID, categoryID)
	if err != nil {
		return Category{}, err
	}
	r := Rule{uuid.New(), strings.TrimSpace(keyword)}
	if r.Keyword == "" {
		return Category{}, ErrRuleKeyword
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO category_rules (id, category_id, keyword, created_at)
		VALUES ($1, $2, $3, now()) ON CONFLICT (category_id, keyword) DO NOTHING`,
		r.ID, categoryID, r.Keyword)
	if err != nil {
		return Category{}, fmt.Errorf("insert rule: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Category{}, fmt.Errorf("insert rule: %w", err)
	}
	if n == 0 {
		return Category{}, ErrDuplicateRule
	}
	c.Rules = append(c.Rules, r)
	return c, nil
}

// RemoveRule removes a rule and returns the category without it.
func (s *Store) RemoveRule(ctx context.Context, userID, categoryID, ruleID uuid.UUID) (Category, error) {
	c, err := s.category(ctx, userID, categoryID)
	if err != nil {
		return Category{}, err
	}
	if ruleID == uuid.Nil {
		return Category{}, ErrRuleID
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM category_rules WHERE id = $1 AND category_id = $2`, ruleID, categoryID)
	if err != nil {
		return Category{}, fmt.Errorf("delete rule: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Category{}, fmt.Errorf("delete rule: %w", err)
	}
	if n == 0 {
		return Category{}, ErrRuleNotFound
	}
	c.Rules = slices.DeleteFunc(c.Rules, func(r Rule) bool { return r.ID == ruleID })
	return c, nil
}
