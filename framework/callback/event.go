package callback

import "time"

type EventType string

const (
	EventStart   EventType = "start"
	EventSuccess EventType = "success"
	EventError   EventType = "error"
)

type Event struct {
	Component string
	Type      EventType
	Timestamp time.Time
	Duration  time.Duration
	Err       error
}
