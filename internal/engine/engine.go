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
	Tags      []string // Optional tags filter for named `checks:`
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
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean != "" {
			filterSet[clean] = true
			if norm := config.NormalizeProviderID(clean); norm != "" {
				filterSet[norm] = true
			}
		}
	}

	tagSet := make(map[string]bool)
	for _, raw := range opts.Tags {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean != "" {
			tagSet[clean] = true
		}
	}

	type checkTarget struct {
		targetID    string
		displayName string
		provider    providers.Provider
		cfg         config.ProviderConfig
		isNamed     bool
	}

	var targets []checkTarget

	// 1. Named multi-account/environment entries under `checks:`
	for _, chk := range e.cfg.Checks {
		if !chk.IsEnabled() {
			continue
		}
		normProv := config.NormalizeProviderID(chk.Provider)
		if len(filterSet) > 0 && !filterSet[normProv] && !filterSet[strings.ToLower(chk.Name)] {
			continue
		}
		if len(tagSet) > 0 && !chk.HasTag(tagSet) {
			continue
		}
		prov, ok := providers.Get(normProv)
		if !ok {
			continue
		}
		targets = append(targets, checkTarget{
			targetID:    chk.Name,
			displayName: fmt.Sprintf("%s (%s)", prov.Name(), chk.Name),
			provider:    prov,
			cfg:         chk.ToProviderConfig(),
			isNamed:     true,
		})
	}

	// 2. Simple flat `providers:` shorthand (skipped when `--tag` is specified, as flat entries are untagged)
	if len(tagSet) == 0 {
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
				targets = append(targets, checkTarget{
					targetID:    p.ID(),
					displayName: p.Name(),
					provider:    p,
					cfg:         pCfg,
					isNamed:     false,
				})
			}
		}
	}

	if opts.DryRun {
		var dryResults []model.ProviderResult
		for _, t := range targets {
			detected := t.provider.Detect(e.resolver)
			if !detected && hasCustomEnvOverride(t.cfg, e.resolver) {
				detected = true
			}
			statusLabel := "Credentials detected locally (ready)"
			if !detected {
				statusLabel = "Credentials not detected locally (live check would report missing keys)"
			}
			dryResults = append(dryResults, model.ProviderResult{
				ID:        t.targetID,
				Name:      t.displayName,
				Category:  t.provider.Category(),
				Mode:      t.provider.Mode(),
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
	resultsMap := make(map[string]model.ProviderResult, len(targets))

	g, gCtx := errgroup.WithContext(ctx)

	for _, t := range targets {
		target := t
		g.Go(func() error {
			var res *model.ProviderResult
			func() {
				defer func() {
					if r := recover(); r != nil {
						res = &model.ProviderResult{
							ID:        target.targetID,
							Name:      target.displayName,
							Category:  target.provider.Category(),
							Mode:      target.provider.Mode(),
							Status:    model.StatusCritical,
							Error:     fmt.Sprintf("internal provider panic: %v", r),
							Timestamp: time.Now(),
						}
					}
				}()

				cc := &providers.CheckContext{
					Ctx:      gCtx,
					Client:   e.client,
					Resolver: e.resolver,
					Config:   target.cfg,
				}

				checked, err := target.provider.Check(cc)
				if err != nil {
					res = &model.ProviderResult{
						ID:        target.targetID,
						Name:      target.displayName,
						Category:  target.provider.Category(),
						Mode:      target.provider.Mode(),
						Status:    model.StatusCritical,
						Error:     err.Error(),
						Timestamp: time.Now(),
					}
					return
				}
				if checked == nil {
					res = &model.ProviderResult{
						ID:        target.targetID,
						Name:      target.displayName,
						Category:  target.provider.Category(),
						Mode:      target.provider.Mode(),
						Status:    model.StatusUnknown,
						Error:     "provider returned empty result",
						Timestamp: time.Now(),
					}
					return
				}
				res = checked
			}()

			if target.isNamed {
				res.ID = target.targetID
				res.Name = target.displayName
			}

			secrets := e.resolver.ResolvedSecrets()
			res.Error = config.ScrubSecrets(res.Error, secrets)
			res.Details = config.ScrubSecrets(res.Details, secrets)
			if (res.Status == model.StatusCritical || res.Status == model.StatusWarn) && res.Suggestion == "" {
				if rule, matched := translator.Explain(strings.TrimSpace(res.Error + " " + res.Details)); matched {
					res.Suggestion = config.ScrubSecrets(fmt.Sprintf("%s — %s", rule.Title, rule.Action), secrets)
				}
			}

			mu.Lock()
			resultsMap[target.targetID] = *res
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	// Reassemble in deterministic target order
	var orderedResults []model.ProviderResult
	okCount, warnCount, critCount := 0, 0, 0

	for _, target := range targets {
		if res, exists := resultsMap[target.targetID]; exists {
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

func hasCustomEnvOverride(cfg config.ProviderConfig, r *config.SecretResolver) bool {
	if r == nil {
		return false
	}
	for _, key := range []string{
		cfg.APIKeyEnv,
		cfg.TokenEnv,
		cfg.SecretKeyEnv,
		cfg.AccountSIDEnv,
		cfg.ConsumerKeyEnv,
	} {
		if strings.TrimSpace(key) != "" && r.Get(key) != "" {
			return true
		}
	}
	return false
}
