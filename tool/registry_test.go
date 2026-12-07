package tool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/GunjanPatel359/ergon/model"
)

func call(id, name, args string) model.ToolCall {
	return model.ToolCall{ID: id, Name: name, Args: json.RawMessage(args)}
}

func readTool(name string) Tool {
	return New(name, "", ClassRead, func(_ context.Context, a noArgs) (string, error) {
		return name + " ran", nil
	})
}

func TestRegistryKeepsRegistrationOrder(t *testing.T) {
	r := NewRegistry(AllowAll{}, readTool("alpha"), readTool("beta"), readTool("gamma"))

	var names []string
	for _, d := range r.Defs() {
		names = append(names, d.Name)
	}
	want := []string{"alpha", "beta", "gamma"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("Defs order = %v, want %v", names, want)
		}
	}
}

func TestRegistryCallRunsTheTool(t *testing.T) {
	r := NewRegistry(AllowAll{}, readTool("alpha"))

	out, err := r.Call(context.Background(), call("c1", "alpha", `{}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out != "alpha ran" {
		t.Fatalf("output = %q", out)
	}
}

func TestRegistryCallRejectsAnUnknownTool(t *testing.T) {
	r := NewRegistry(AllowAll{}, readTool("alpha"))

	_, err := r.Call(context.Background(), call("c1", "nope", `{}`))
	if !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("err = %v, want ErrUnknownTool", err)
	}
}

func TestReadOnlyGateDeniesWritesAndExecs(t *testing.T) {
	write := New("save", "", ClassWrite, func(_ context.Context, a noArgs) (string, error) {
		t.Fatal("a denied tool must never run")
		return "", nil
	})
	r := NewRegistry(ReadOnly{}, readTool("alpha"), write)

	if _, err := r.Call(context.Background(), call("c1", "save", `{}`)); !errors.Is(err, ErrDenied) {
		t.Fatalf("err = %v, want ErrDenied", err)
	}
	if _, err := r.Call(context.Background(), call("c2", "alpha", `{}`)); err != nil {
		t.Fatalf("a read tool must still pass the read-only gate: %v", err)
	}
}

func TestRegistryStillAdvertisesDeniedTools(t *testing.T) {
	write := New("save", "", ClassWrite, func(_ context.Context, a noArgs) (string, error) { return "", nil })
	r := NewRegistry(ReadOnly{}, write)

	if len(r.Defs()) != 1 {
		t.Fatal("the gate decides what may run, not what the model is told exists")
	}
}

func TestNewRegistryPanicsOnADuplicateName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("two tools with one name must not silently shadow each other")
		}
	}()
	NewRegistry(AllowAll{}, readTool("alpha"), readTool("alpha"))
}
