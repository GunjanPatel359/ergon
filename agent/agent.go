package agent

import "github.com/GunjanPatel359/ergon/model"

// Config is how an Agent is built. Provider is required; everything else has a
// working default.
type Config struct {
	Provider  model.Provider
	System    string
	Model     string
	MaxTokens int
}

// Agent runs a conversation against a model.
type Agent struct {
	cfg Config
}

// New builds an Agent.
func New(cfg Config) *Agent { return &Agent{cfg: cfg} }
