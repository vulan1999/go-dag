package connection

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func setupTestRepo(t *testing.T) *SQLiteRepository {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	// One connection so every query sees the same in-memory database.
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	repo, err := NewSQLiteRepository(db)
	if err != nil {
		t.Fatalf("failed to init repository: %v", err)
	}
	return repo
}

func TestSQLiteRepository_CRUD(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()

	c := &Connection{
		ID: "c-1", Name: "Warehouse", Driver: "postgres", DSN: "x",
		Host: "db.local", Port: 5432, Username: "etl", Password: "p@ss", Database: "dw",
	}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetByID(ctx, "c-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("expected %+v, got %+v", c, got)
	}

	c.Name, c.DSN, c.Port = "Warehouse 2", "y", 6543
	if err := repo.Update(ctx, c); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = repo.GetByID(ctx, "c-1")
	if got.Name != "Warehouse 2" || got.DSN != "y" || got.Port != 6543 {
		t.Errorf("update not persisted: %+v", got)
	}

	if err := repo.Delete(ctx, "c-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.GetByID(ctx, "c-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestSQLiteRepository_ListSortedByName(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	for _, c := range []*Connection{
		{ID: "1", Name: "beta", Driver: "sqlite3", DSN: "b"},
		{ID: "2", Name: "Alpha", Driver: "sqlite3", DSN: "a"},
	} {
		if err := repo.Create(ctx, c); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].Name != "Alpha" || list[1].Name != "beta" {
		t.Errorf("expected connections sorted by name, got %+v", list)
	}
}

func TestSQLiteRepository_NameTaken(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	_ = repo.Create(ctx, &Connection{ID: "1", Name: "Main", Driver: "sqlite3", DSN: "a"})
	_ = repo.Create(ctx, &Connection{ID: "2", Name: "Other", Driver: "sqlite3", DSN: "b"})

	if err := repo.Create(ctx, &Connection{ID: "3", Name: "main", Driver: "sqlite3", DSN: "c"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("expected ErrNameTaken on create (case-insensitive), got %v", err)
	}
	if err := repo.Update(ctx, &Connection{ID: "2", Name: "MAIN", Driver: "sqlite3", DSN: "b"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("expected ErrNameTaken on update, got %v", err)
	}
}

func TestSQLiteRepository_NotFound(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	if err := repo.Update(ctx, &Connection{ID: "missing", Name: "x", Driver: "sqlite3"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound on update, got %v", err)
	}
	if err := repo.Delete(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound on delete, got %v", err)
	}
}
