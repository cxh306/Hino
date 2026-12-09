package provider

import "time"

type Config struct {
	Provider        string
	Model           string
	BaseURL         string
	APIKey          string
	Timeout         time.Duration
	ReasoningEffort string
}
