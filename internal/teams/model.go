package teams

import "time"

// Team groups projects together.
type Team struct {
	ID        string
	Name      string
	Slug      string
	CreatedAt time.Time
}
