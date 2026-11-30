package flutterwave_test

import (
	"context"
	"testing"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"github.com/ClayMichael2004/apipulse/internal/providers/flutterwave"
)

func TestFlutterwaveProvider(t *testing.T) {
	p := &flutterwave.FlutterwaveProvider{}
	if p.ID() != "flutterwave" {
		t.Fatalf("expected ID flutterwave, got %s", p.ID())
	}
	if p.Mode() != model.ModeBalance {
		t.Fatalf("expected ModeBalance, got %s", p.Mode())
	}

	tempDir := t.TempDir()
	resolver := config.NewSecretResolver(tempDir)
	if p.Detect(resolver) {
		t.Errorf("expected Detect=false for empty env")
	}

	cc := &providers.CheckContext{
		Ctx:      context.Background(),
		Client:   nil,
		Resolver: resolver,
		Config:   config.ProviderConfig{},
	}
	res, err := p.Check(cc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != model.StatusCritical {
		t.Errorf("expected StatusCritical for missing key, got %s", res.Status)
	}
}
