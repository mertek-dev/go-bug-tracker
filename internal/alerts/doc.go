// Package alerts evaluates alert rules (new issue, regression, unmute, volume
// spike, monitor failure) and delivers notifications via Email, outbound Webhooks,
// and Slack. Delivery is queued and retried via the jobs package.
package alerts
