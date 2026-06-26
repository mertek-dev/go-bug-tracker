package monitors

import "go-bug-tracker/internal/netguard"

// SSRFGuard guards uptime targets against server-side request forgery. It is an
// alias for the shared netguard.Guard (also used by the alert webhook sender).
type SSRFGuard = netguard.Guard

// NewSSRFGuard builds a guard; allowPrivate (MONITOR_ALLOW_PRIVATE_TARGETS) lets
// trusted self-hosted deployments monitor internal services.
func NewSSRFGuard(allowPrivate bool) *SSRFGuard { return netguard.New(allowPrivate) }
