// Package auth handles users, password hashing (argon2id), login sessions, and
// API tokens. Single-tenant: users have a global role (admin/member); there are no
// organizations or teams.
package auth
