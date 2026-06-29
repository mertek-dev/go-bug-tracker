-- Priority can auto-derive from volume/users/escalation in the background, but a
-- user who sets priority by hand should not have it overwritten. priority_locked
-- is set to 1 on a manual SetPriority; the auto-deriver skips locked issues.
ALTER TABLE issues ADD COLUMN priority_locked INTEGER NOT NULL DEFAULT 0;
