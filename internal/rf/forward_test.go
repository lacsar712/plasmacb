package rf_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/rf"
)

func TestErrRFReflectErrorsIsAcrossWrap(t *testing.T) {
	a := rf.NewAmplifier(100, 0.001)
	_, err := a.Deliver(context.Background(), 6, 200)
	if err == nil {
		t.Fatal("expected reflect fault")
	}
	wrapped := fmt.Errorf("etch path coordinator: %w", err)
	if !errors.Is(wrapped, rf.ErrRFReflect) || !errors.Is(wrapped, model.EtchRecoverable) {
		t.Fatalf("wrap chain failed: %v", wrapped)
	}
}
