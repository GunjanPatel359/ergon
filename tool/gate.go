package tool

import (
	"errors"
	"fmt"
)

// Class is what a tool does, which is what a Gate decides on. It is set by
// whoever defines the tool, never by the model and never by a remote server.
type Class uint8

// What a tool does, from the Gate's point of view.
const (
	ClassRead Class = iota
	ClassWrite
	ClassExec
)

var classNames = []string{"read", "write", "exec"}

func (c Class) String() string {
	if int(c) < len(classNames) {
		return classNames[c]
	}
	return fmt.Sprintf("Class(%d)", uint8(c))
}

// Errors a Call can fail with. Both are reported back to the model as a tool
// result so it can correct itself.
var (
	ErrUnknownTool = errors.New("unknown tool")
	ErrDenied      = errors.New("denied")
)

// Gate decides whether a call may run. It sees the tool's name and class, so a
// policy can be as coarse as "no writes" or as fine as one name at a time.
type Gate interface {
	Allow(name string, class Class) error
}

// AllowAll permits every tool. Suitable for tests and trusted scripts.
type AllowAll struct{}

// Allow permits everything.
func (AllowAll) Allow(string, Class) error { return nil }

// ReadOnly permits reads and refuses everything else.
type ReadOnly struct{}

// Allow permits reads and refuses everything else.
func (ReadOnly) Allow(name string, class Class) error {
	if class == ClassRead {
		return nil
	}
	return fmt.Errorf("%w: %q is a %s tool and this run is read-only", ErrDenied, name, class)
}
