-- Phase 14: inbound filters. Per-project JSON config controlling which events are
-- dropped in the digest (before grouping + storage) as known noise — web
-- crawlers, legacy browsers, localhost, or denylisted releases / error messages.
ALTER TABLE projects ADD COLUMN inbound_filters TEXT NOT NULL DEFAULT '{}';
