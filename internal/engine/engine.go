package engine

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
	"github.com/ClayMichael2004/apipulse/internal/providers"
	"golang.org/x/sync/errgroup"
)

// CheckOptions configures a batch check run.
type CheckOptions struct {
	Timeout   time.Duration
	Directory string
	All       bool // Check all registered providers even if keys not auto-detected
}

// EngineResult aggregates results from all executed provider checks.
type EngineResult struct {
	Results   []model.ProviderResult `json:"results"`
	Duration  time.Duration          `json:"duration"`
	Total     int                    `json:"total"`
	OKCount   int                    `json:"ok_count"`
	WarnCount int                    `json:"warn_count"`
	CritCount int                    `json:"critical_count"`
}

// HasFailures returns true if any check produced WARN or CRITICAL status.
func (er *EngineResult) HasFailures() bool {
	return er.CritCount > 0 || er.WarnCount > 0
}

// Engine orchestrates concurrent provider execution.
type Engine struct {
	cfg      *config.Config
	resolver *config.SecretResolver
	client   *http.Client
}

// NewEngine creates an engine instance.
func NewEngine(cfg *config.Config, resolver *config.SecretResolver) *Engine {
	// Per-request timeout is controlled via context.WithTimeout in Run(), so we do not hardcode
	// http.Client.Timeout here (which previously broke --timeout > 6000ms).
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   4000 * time.Millisecond,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		TLSHandshakeTimeout: 3500 * time.Millisecond,
		MaxIdleConns:        20,
		IdleConnTimeout:     15 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Engine{
		cfg:      cfg,
		resolver: resolver,
		client:   client,
	}
}

// Run executes all detected or configured provider checks concurrently.
func (e *Engine) Run(parentCtx context.Context, opts CheckOptions) (*EngineResult, error) {
	startTime := time.Now()

	if parentCtx == nil {
		parentCtx = context.Background()
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 6000 * time.Millisecond
	}

	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	allProviders := providers.GetAll()

	// Filter providers to execute
	var targets []providers.Provider
	for _, p := range allProviders {
		pCfg, hasCfg := e.cfg.Providers[p.ID()]
		if hasCfg && !pCfg.Enabled {
			continue // Explicitly disabled
		}

		if opts.All || p.Detect(e.resolver) {
			targets = append(targets, p)
		}
	}

	var mu sync.Mutex
	resultsMap := make(map[string]model.ProviderResult)

	g, gCtx := errgroup.WithContext(ctx)

	for _, p := range targets {
		provider := p
		g.Go(func() error {
			var res *model.ProviderResult
			func() {
				defer func() {
					if r := recover(); r != nil {
						res = &model.ProviderResult{
							ID:        provider.ID(),
							Name:      provider.Name(),
							Category:  provider.Category(),
							Mode:      provider.Mode(),
							Status:    model.StatusCritical,
							Error:     fmt.Sprintf("internal provider panic: %v", r),
							Timestamp: time.Now(),
						}
					}
				}()

				pCfg := e.cfg.Providers[provider.ID()]
				cc := &providers.CheckContext{
					Ctx:      gCtx,
					Client:   e.client,
					Resolver: e.resolver,
					Config:   pCfg,
				}

				checked, err := provider.Check(cc)
				if err != nil {
					res = &model.ProviderResult{
						ID:        provider.ID(),
						Name:      provider.Name(),
						Category:  provider.Category(),
						Mode:      provider.Mode(),
						Status:    model.StatusCritical,
						Error:     err.Error(),
						Timestamp: time.Now(),
					}
					return
				}
				if checked == nil {
					res = &model.ProviderResult{
						ID:        provider.ID(),
						Name:      provider.Name(),
						Category:  provider.Category(),
						Mode:      provider.Mode(),
						Status:    model.StatusUnknown,
						Error:     "provider returned empty result",
						Timestamp: time.Now(),
					}
					return
				}
				res = checked
			}()

			secrets := e.resolver.ResolvedSecrets()
			res.Error = config.ScrubSecrets(res.Error, secrets)
			res.Details = config.ScrubSecrets(res.Details, secrets)

			mu.Lock()
			resultsMap[provider.ID()] = *res
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	// Reassemble in original registration order
	var orderedResults []model.ProviderResult
	okCount, warnCount, critCount := 0, 0, 0

	for _, p := range targets {
		if res, exists := resultsMap[p.ID()]; exists {
			orderedResults = append(orderedResults, res)
			switch res.Status {
			case model.StatusOK:
				okCount++
			case model.StatusWarn:
				warnCount++
			case model.StatusCritical:
				critCount++
			}
		}
	}

	return &EngineResult{
		Results:   orderedResults,
		Duration:  time.Since(startTime),
		Total:     len(orderedResults),
		OKCount:   okCount,
		WarnCount: warnCount,
		CritCount: critCount,
	}, nil
}
