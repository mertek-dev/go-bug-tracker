// Package participants tracks issue social state: who has viewed an issue
// (seen-by) and who is subscribed to its activity (participants). Users are
// auto-subscribed when they comment on, are assigned to, or are @mentioned in
// an issue; an explicit unsubscribe survives those implicit reasons.
package participants

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"
)

// Subscription reasons.
const (
	ReasonAssigned  = "assigned"
	ReasonCommented = "commented"
	ReasonMentioned = "mentioned"
	ReasonManual    = "manual"
)

// Viewer is a user who has opened an issue.
type Viewer struct {
	UserID      string
	DisplayName string
	Email       string
	LastSeen    time.Time
}

// Participant is a user subscribed to an issue's activity.
type Participant struct {
	UserID      string
	DisplayName string
	Email       string
	Reason      string
}

// Service owns seen + subscription state.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService builds the participants service.
func NewService(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// Seen records that userID viewed issueID now (upsert last_seen).
func (s *Service) Seen(ctx context.Context, issueID, userID string) error {
	if issueID == "" || userID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO issue_seen (issue_id, user_id, last_seen) VALUES (?, ?, ?)
		 ON CONFLICT(issue_id, user_id) DO UPDATE SET last_seen = excluded.last_seen`,
		issueID, userID, s.now().UnixMilli())
	return err
}

// Viewers lists users who have seen an issue, most recently first.
func (s *Service) Viewers(ctx context.Context, issueID string) ([]Viewer, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT v.user_id, COALESCE(u.display_name, ''), COALESCE(u.email, ''), v.last_seen
		 FROM issue_seen v JOIN users u ON u.id = v.user_id
		 WHERE v.issue_id = ? ORDER BY v.last_seen DESC, v.user_id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Viewer
	for rows.Next() {
		var v Viewer
		var ms int64
		if err := rows.Scan(&v.UserID, &v.DisplayName, &v.Email, &ms); err != nil {
			return nil, err
		}
		v.LastSeen = time.UnixMilli(ms)
		out = append(out, v)
	}
	return out, rows.Err()
}

// Subscribe auto-subscribes userID with the given reason, but never overrides an
// explicit unsubscribe or an existing subscription's reason (first reason wins).
func (s *Service) Subscribe(ctx context.Context, issueID, userID, reason string) error {
	if issueID == "" || userID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO issue_subscriptions (issue_id, user_id, subscribed, reason, created_at)
		 VALUES (?, ?, 1, ?, ?)
		 ON CONFLICT(issue_id, user_id) DO NOTHING`,
		issueID, userID, reason, s.now().UnixMilli())
	return err
}

// SetSubscribed sets an explicit (manual) subscribe/unsubscribe for a user.
func (s *Service) SetSubscribed(ctx context.Context, issueID, userID string, on bool) error {
	sub := 0
	if on {
		sub = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO issue_subscriptions (issue_id, user_id, subscribed, reason, created_at)
		 VALUES (?, ?, ?, 'manual', ?)
		 ON CONFLICT(issue_id, user_id) DO UPDATE SET subscribed = excluded.subscribed, reason = 'manual'`,
		issueID, userID, sub, s.now().UnixMilli())
	return err
}

// Participants lists the subscribed users (those who receive activity).
func (s *Service) Participants(ctx context.Context, issueID string) ([]Participant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT sub.user_id, COALESCE(u.display_name, ''), COALESCE(u.email, ''), sub.reason
		 FROM issue_subscriptions sub JOIN users u ON u.id = sub.user_id
		 WHERE sub.issue_id = ? AND sub.subscribed = 1
		 ORDER BY sub.created_at, sub.user_id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Participant
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.UserID, &p.DisplayName, &p.Email, &p.Reason); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Subscribed reports whether userID is currently subscribed to issueID, and
// whether a subscription row exists at all.
func (s *Service) Subscribed(ctx context.Context, issueID, userID string) (subscribed, exists bool, err error) {
	var sub int
	err = s.db.QueryRowContext(ctx,
		`SELECT subscribed FROM issue_subscriptions WHERE issue_id = ? AND user_id = ?`,
		issueID, userID).Scan(&sub)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return sub == 1, true, nil
}

var mentionRe = regexp.MustCompile(`@([A-Za-z0-9._+\-]+(?:@[A-Za-z0-9.\-]+)?)`)

// ParseMentions extracts @-mention tokens from a comment body (lower-cased,
// de-duplicated). A token is a handle (@alice), an email (@a@b.com), or a
// display-name-without-spaces; the caller resolves it to a user.
func ParseMentions(body string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mentionRe.FindAllStringSubmatch(body, -1) {
		tok := strings.ToLower(strings.TrimRight(m[1], "."))
		if tok == "" || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}
