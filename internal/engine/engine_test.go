package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/engine"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
)

type panicProvider struct{}

func (p *panicProvider) ID() string                          { return "test_panic_provider" }
func (p *panicProvider) Name() string                        { return "Panic Test" }
func (p *panicProvider) Category() string                    { return "Test" }
func (p *panicProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *panicProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *panicProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	panic("simulated unexpected provider crash")
}

type slowContextCheckProvider struct {
	deadlineDiff time.Duration
}

func (p *slowContextCheckProvider) ID() string                          { return "test_deadline_provider" }
func (p *slowContextCheckProvider) Name() string                        { return "Deadline Test" }
func (p *slowContextCheckProvider) Category() string                    { return "Test" }
func (p *slowContextCheckProvider) Mode() model.ProviderMode            { return model.ModeProbe }
func (p *slowContextCheckProvider) Detect(r *config.SecretResolver) bool { return false }
func (p *slowContextCheckProvider) Check(cc *providers.CheckContext) (*model.ProviderResult, error) {
	if deadline, ok := cc.Ctx.Deadline(); ok {
		p.deadlineDiff = time.Until(deadline)
	}
	return &model.ProviderResult{
		ID:     p.ID(),
		Name:   p.Name(),
		Status: model.StatusOK,
		Value:  "OK",
	}, nil
}

func TestEnginePanicIsolationAndCustomTimeout(t *testing.T) {
	deadlineProv := &slowContextCheckProvider{}
	providers.Register(&panicProvider{})
	providers.Register(deadlineProv)

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0644)

	cfg := &config.Config{
		Version: 1,
		Providers: map[string]config.ProviderConfig{
			"test_panic_provider":    {Enabled: true},
			"test_deadline_provider": {Enabled: true},
			// Disable real network providers for isolated unit test
			"africas_talking": {Enabled: false},
			"mobilesasa":      {Enabled: false},
			"paystack":        {Enabled: false},
			"twilio":          {Enabled: false},
			"brevo":           {Enabled: false},
			"flutterwave":     {Enabled: false},
			"termii":          {Enabled: false},
			"wasiliana":       {Enabled: false},
			"daraja":          {Enabled: false},
			"openai":          {Enabled: false},
		},
	}

	eng := engine.NewEngine(cfg, config.NewSecretResolver(dir))
	res, err := eng.Run(context.Background(), engine.CheckOptions{
		Timeout:   10 * time.Second,
		Directory: dir,
		All:       true,
	})
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}

	if res.Total != 2 {
		t.Fatalf("expected 2 results, got %d", res.Total)
	}
	if deadlineProv.deadlineDiff < 8*time.Second {
		t.Fatalf("expected engine context deadline >= 8s when Timeout=10s, got %v", deadlineProv.deadlineDiff)
	}

	var sawPanicRecovered bool
	for _, r := range res.Results {
		if r.ID == "test_panic_provider" {
			if r.Status != model.StatusCritical || !strings.Contains(r.Error, "panic") {
				t.Fatalf("expected recovered panic as StatusCritical, got %+v", r)
			}
			sawPanicRecovered = true
		}
	}
	if !sawPanicRecovered {
		t.Fatalf("did not find recovered panic provider result")
	}
}
