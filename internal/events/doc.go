// Package events stores individual error Event occurrences (raw JSON + denormalized
// columns) and implements retention/eviction by age + relevance once a project
// exceeds its event cap, preserving first-seen and regression markers.
package events
