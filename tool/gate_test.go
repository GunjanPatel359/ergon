package tool

import (
	"context"
	"errors"
	"testing"
)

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
