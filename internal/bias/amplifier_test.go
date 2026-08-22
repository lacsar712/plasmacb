package rf_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/bias"
)

func TestEtchRecoverableErrorsIsAcrossWrap(t *testing.T) {
	a := rf.NewAmplifier(100, 0.001) // tiny reflect budget forces recoverable fault
	_, err := a.Deliver(context.Background(), 6, 200)
	if err == nil {
		t.Fatal("expected recoverable rf fault")
	}
	wrapped := fmt.Errorf("etch path coordinator: %w", err)
	if !errors.Is(wrapped, model.EtchRecoverable) {
		t.Fatalf("errors.Is EtchRecoverable failed: %v", wrapped)
	}
	if rf.Classify(wrapped) != "recoverable" {
		t.Fatalf("classify=%q", rf.Classify(wrapped))
	}
}
