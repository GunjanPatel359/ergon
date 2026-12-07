package agent

import (
	"github.com/GunjanPatel359/ergon/model"
	"github.com/GunjanPatel359/ergon/tool"
)

const defaultMaxSteps = 8

// Config is how an Agent is built. Provider is required; everything else has a
// working default.
type Config struct {
	Provider  model.Provider
	Tools     *tool.Registry
	System    string
	Model     string
	MaxTokens int
	// MaxSteps caps model turns in one run. Zero means defaultMaxSteps.
	MaxSteps int
}

// Agent runs a conversation against a model, using tools when the model asks.
type Agent struct {
	cfg Config
}

// New builds an Agent. MaxSteps defaults when unset.
func New(cfg Config) *Agent {
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = defaultMaxSteps
	}
	return &Agent{cfg: cfg}
}
