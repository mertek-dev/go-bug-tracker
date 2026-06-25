// Package org holds the single-organization settings (name + defaults). The
// product is single-org by design; this is one row in org_settings.
package org

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrInvalidName is returned when the org name is empty.
var ErrInvalidName = errors.New("organization name must not be empty")

// Settings is the install-wide organization configuration.
type Settings struct {
	Name                      string
	DefaultRetentionMaxEvents int
	UpdatedAt                 time.Time
}

// Service reads + updates the single org_settings row.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService builds the org settings service.
func NewService(db *sql.DB) *Service { return &Service{db: db, now: time.Now} }

// Get returns the organization settings.
func (s *Service) Get(ctx context.Context) (*Settings, error) {
	var out Settings
	var updatedMS int64
	err := s.db.QueryRowContext(ctx,
		`SELECT name, default_retention_max_events, updated_at FROM org_settings WHERE id = 1`).
		Scan(&out.Name, &out.DefaultRetentionMaxEvents, &updatedMS)
	if err != nil {
		return nil, err
	}
	out.UpdatedAt = time.UnixMilli(updatedMS)
	return &out, nil
}

// Update sets the org name and default retention.
func (s *Service) Update(ctx context.Context, name string, defaultRetention int) (*Settings, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	if defaultRetention < 0 {
		defaultRetention = 0
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE org_settings SET name = ?, default_retention_max_events = ?, updated_at = ? WHERE id = 1`,
		name, defaultRetention, s.now().UnixMilli()); err != nil {
		return nil, err
	}
	return s.Get(ctx)
}
