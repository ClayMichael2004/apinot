package engine

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/translator"
	"golang.org/x/sync/errgroup"
)

// CheckOptions configures a batch check run.
type CheckOptions struct {
	Timeout   time.Duration
	Directory string
	All       bool     // Check all registered providers even if keys not auto-detected
	Providers []string // Optional provider IDs/aliases filter
	DryRun    bool     // Inspect local config & credential presence without network requests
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

type retryingTransport struct {
	base http.RoundTripper
}

func (rt *retryingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(req)

	// Retry once for idempotent GET/HEAD requests on transient network errors or 429/502/503/504.
	if (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.Body != nil {
		return resp, err
	}
	shouldRetry := false
	if err != nil && req.Context().Err() == nil {
		shouldRetry = true
	} else if err == nil && resp != nil && (resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusBadGateway ||
		resp.StatusCode == http.StatusServiceUnavailable ||
		resp.StatusCode == http.StatusGatewayTimeout) {
		shouldRetry = true
	}

	if !shouldRetry {
		return resp, err
	}

	if resp != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4*1024))
		resp.Body.Close()
	}

	jitter := 150*time.Millisecond + time.Duration(rand.Intn(150))*time.Millisecond
	timer := time.NewTimer(jitter)
	select {
	case <-req.Context().Done():
		timer.Stop()
		if err != nil {
			return nil, err
		}
		return nil, req.Context().Err()
	case <-timer.C:
	}

	return rt.base.RoundTrip(req.Clone(req.Context()))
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
		Transport: &retryingTransport{base: transport},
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

	filterSet := make(map[string]bool)
	for _, raw := range opts.Providers {
		norm := config.NormalizeProviderID(raw)
		if norm != "" {
			filterSet[norm] = true
		}
	}

	// Filter providers to execute.
	// Providers explicitly marked enabled:true in config are always included even if keys are missing,
	// so CI catches omitted production secrets instead of silently passing.
	var targets []providers.Provider
	for _, p := range allProviders {
		if len(filterSet) > 0 && !filterSet[p.ID()] {
			continue
		}

		pCfg, hasCfg := e.cfg.Providers[p.ID()]
		if hasCfg && !pCfg.Enabled && !filterSet[p.ID()] {
			continue // Explicitly disabled
		}

		explicitlyEnabled := e.cfg.ExplicitProviders != nil && e.cfg.ExplicitProviders[p.ID()]
		if opts.All || len(filterSet) > 0 || explicitlyEnabled || p.Detect(e.resolver) {
			targets = append(targets, p)
		}
	}

	if opts.DryRun {
		var dryResults []model.ProviderResult
		for _, p := range targets {
			statusLabel := "Credentials detected locally (ready)"
			if !p.Detect(e.resolver) {
				statusLabel = "Credentials not detected locally (live check would report missing keys)"
			}
			dryResults = append(dryResults, model.ProviderResult{
				ID:        p.ID(),
				Name:      p.Name(),
				Category:  p.Category(),
				Mode:      p.Mode(),
				Status:    model.StatusOK,
				Value:     "DRY-RUN (no network call)",
				Details:   statusLabel,
				Timestamp: time.Now(),
			})
		}
		return &EngineResult{
			Results:  dryResults,
			Duration: time.Since(startTime),
			Total:    len(dryResults),
			OKCount:  len(dryResults),
		}, nil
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
			if (res.Status == model.StatusCritical || res.Status == model.StatusWarn) && res.Suggestion == "" {
				if rule, matched := translator.Explain(strings.TrimSpace(res.Error + " " + res.Details)); matched {
					res.Suggestion = config.ScrubSecrets(fmt.Sprintf("%s — %s", rule.Title, rule.Action), secrets)
				}
			}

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
