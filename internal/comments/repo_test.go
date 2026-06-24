package comments

import (
	"context"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) *Service {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "comments.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// Author row so ListByIssue can join a display name.
	if _, err := db.Exec(
		`INSERT INTO users (id, email, password_hash, display_name, role, is_active, created_at)
		 VALUES (?, ?, ?, ?, ?, 1, 0)`,
		"user-1", "jane@example.com", "x", "Jane Dev", "admin"); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return NewService(NewRepository(db))
}

func TestAddAndList(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	const issueID = "issue-1"

	c1, err := s.Add(ctx, issueID, "user-1", "  first comment  ")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if c1.Body != "first comment" {
		t.Fatalf("body = %q, want trimmed", c1.Body)
	}
	if c1.AuthorName != "Jane Dev" {
		t.Fatalf("author = %q, want Jane Dev", c1.AuthorName)
	}
	if c1.ID == "" {
		t.Fatal("expected an id")
	}

	if _, err := s.Add(ctx, issueID, "user-1", "second"); err != nil {
		t.Fatalf("add 2: %v", err)
	}
	// A comment on a different issue must not leak into this issue's thread.
	if _, err := s.Add(ctx, "other-issue", "user-1", "elsewhere"); err != nil {
		t.Fatalf("add other: %v", err)
	}

	list, err := s.List(ctx, issueID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	if list[0].Body != "first comment" || list[1].Body != "second" {
		t.Fatalf("order wrong: %q, %q", list[0].Body, list[1].Body)
	}
}

func TestAddRejectsEmpty(t *testing.T) {
	s := newService(t)
	if _, err := s.Add(context.Background(), "issue-1", "user-1", "   "); err != ErrEmptyBody {
		t.Fatalf("err = %v, want ErrEmptyBody", err)
	}
}

func TestAddTruncatesLongBody(t *testing.T) {
	s := newService(t)
	long := make([]byte, MaxBodyLen+500)
	for i := range long {
		long[i] = 'a'
	}
	c, err := s.Add(context.Background(), "issue-1", "user-1", string(long))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if len(c.Body) != MaxBodyLen {
		t.Fatalf("body len = %d, want %d", len(c.Body), MaxBodyLen)
	}
}
