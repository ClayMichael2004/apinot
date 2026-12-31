package engine

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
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
	Results         []model.ProviderResult `json:"results"`
	Duration        time.Duration          `json:"-"`
	Total           int                    `json:"total"`
	OKCount         int                    `json:"ok_count"`
	WarnCount       int                    `json:"warn_count"`
	CritCount       int                    `json:"critical_count"`
	UnknownCount    int                    `json:"unknown_count,omitempty"`
	UnverifiedCount int                    `json:"unverified_count,omitempty"`
}

// MarshalJSON serializes EngineResult with a clean duration_ms field.
func (er EngineResult) MarshalJSON() ([]byte, error) {
	type Alias EngineResult
	results := er.Results
	if results == nil {
		results = []model.ProviderResult{}
	}
	er.Results = results
	return json.Marshal(&struct {
		Alias
		DurationMs int64 `json:"duration_ms"`
	}{
		Alias:      Alias(er),
		DurationMs: er.Duration.Milliseconds(),
	})
}

// HasFailures returns true if any check produced WARN, CRITICAL, or UNKNOWN status.
func (er *EngineResult) HasFailures() bool {
	return er.CritCount > 0 || er.WarnCount > 0 || er.UnknownCount > 0
}

// Engine orchestrates concurrent provider execution.
type Engine struct {
	cfg           *config.Config
	resolver      *config.SecretResolver
	client        *http.Client
	transport     *http.Transport
	ownsTransport bool
}

type retryingTransport struct {
	base http.RoundTripper
}

func isPermanentTLSError(err error) bool {
	var certErr x509.CertificateInvalidError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	return errors.As(err, &certErr) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr)
}

func retryDelayFromHeader(resp *http.Response, fallback time.Duration) time.Duration {
	if resp == nil {
		return fallback
	}
	if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			if secs > 5 {
				return 5 * time.Second
			}
			return time.Duration(secs) * time.Second
		}
		// RFC 9110 also allows an HTTP-date; honour it (capped) instead of
		// retrying after only the short fallback backoff.
		if when, err := http.ParseTime(ra); err == nil {
			if d := time.Until(when); d > 0 {
				if d > 5*time.Second {
					return 5 * time.Second
				}
				return d
			}
		}
	}
	return fallback
}

func (rt *retryingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(req)

	// Retry once for idempotent GET/HEAD requests on transient network errors or 429/502/503/504.
	if (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.Body != nil {
		return resp, err
	}
	shouldRetry := false
	if err != nil && req.Context().Err() == nil && !isPermanentTLSError(err) {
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

	jitter := 150*time.Millisecond + time.Duration(rand.Intn(150))*time.Millisecond
	delay := retryDelayFromHeader(resp, jitter)

	if resp != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4*1024))
		resp.Body.Close()
	}

	timer := time.NewTimer(delay)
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

// NewHTTPTransport creates a pooled TLS 1.2+ HTTP transport suitable for reuse across watch cycles.
func NewHTTPTransport() *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		TLSHandshakeTimeout: 6 * time.Second,
		MaxIdleConns:        20,
		IdleConnTimeout:     30 * time.Second,
	}
}

// NewEngine creates an engine instance with its own HTTP transport pool.
func NewEngine(cfg *config.Config, resolver *config.SecretResolver) *Engine {
	return NewEngineWithTransport(cfg, resolver, nil)
}

// NewEngineWithTransport creates an engine instance reusing a caller-owned transport when provided.
func NewEngineWithTransport(cfg *config.Config, resolver *config.SecretResolver, shared *http.Transport) *Engine {
	transport := shared
	ownsTransport := false
	if transport == nil {
		transport = NewHTTPTransport()
		ownsTransport = true
	}

	client := &http.Client{
		Transport: &retryingTransport{base: transport},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Engine{
		cfg:           cfg,
		resolver:      resolver,
		client:        client,
		transport:     transport,
		ownsTransport: ownsTransport,
	}
}

// CloseIdleConnections releases idle HTTP keep-alive sockets owned by the engine.
func (e *Engine) CloseIdleConnections() {
	if e != nil && e.ownsTransport && e.transport != nil {
		e.transport.CloseIdleConnections()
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

	namedChecks := make(map[string]bool, len(e.cfg.Checks))
	for _, chk := range e.cfg.Checks {
		if cleanName := strings.ToLower(strings.TrimSpace(chk.Name)); cleanName != "" {
			namedChecks[cleanName] = true
		}
	}

	filterSet := make(map[string]bool)
	for _, raw := range opts.Providers {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		if !config.IsValidProviderID(clean) && !namedChecks[clean] {
			return nil, fmt.Errorf("unknown provider %q (supported: africas_talking [at], mobilesasa [mbs], paystack, flutterwave [flw], termii, twilio, brevo [sib], daraja [mpesa], wasiliana, openai, gemini [google], resend)", raw)
		}
		filterSet[clean] = true
		if norm := config.NormalizeProviderID(clean); norm != "" {
			filterSet[norm] = true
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
		normProv := config.NormalizeProviderID(chk.Provider)
		if !chk.IsEnabled() && !filterSet[strings.ToLower(chk.Name)] && !filterSet[normProv] {
			continue
		}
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
			if hasCfg && !pCfg.IsEnabled() && !filterSet[p.ID()] {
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
		dryResults := make([]model.ProviderResult, 0, len(targets))
		okCount, warnCount := 0, 0
		for _, t := range targets {
			detected, missingSlots := evaluateDryRunCredentials(t.targetID, t.provider, t.isNamed, t.cfg, e.resolver)
			st := model.StatusOK
			statusLabel := "Credentials detected locally (ready)"
			if !detected {
				st = model.StatusWarn
				if len(missingSlots) > 0 {
					statusLabel = fmt.Sprintf("Missing credentials locally (%s)", strings.Join(missingSlots, "; "))
				} else {
					statusLabel = "Credentials not detected locally (live check would report missing keys)"
				}
				warnCount++
			} else {
				okCount++
			}
			dryResults = append(dryResults, model.ProviderResult{
				ID:        t.targetID,
				Name:      t.displayName,
				Category:  t.provider.Category(),
				Mode:      t.provider.Mode(),
				Status:    st,
				Value:     "DRY-RUN (no network call)",
				Details:   statusLabel,
				Timestamp: time.Now(),
			})
		}
		return &EngineResult{
			Results:   dryResults,
			Duration:  time.Since(startTime),
			Total:     len(dryResults),
			OKCount:   okCount,
			WarnCount: warnCount,
		}, nil
	}

	// Index a fixed slice by target position so a named check can never collide with a flat provider entry.
	orderedResults := make([]model.ProviderResult, len(targets))

	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(16)

	for idx, t := range targets {
		i := idx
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
			res.Value = config.ScrubSecrets(res.Value, secrets)
			res.Error = config.ScrubSecrets(res.Error, secrets)
			res.Details = config.ScrubSecrets(res.Details, secrets)
			if (res.Status == model.StatusCritical || res.Status == model.StatusWarn) && res.Suggestion == "" {
				diagInput := strings.TrimSpace(res.Name + " " + res.Error + " " + res.Details)
				if rule, matched := translator.Explain(diagInput); matched {
					res.Suggestion = config.ScrubSecrets(fmt.Sprintf("%s — %s", rule.Title, rule.Action), secrets)
				}
			}

			orderedResults[i] = *res
			return nil
		})
	}

	_ = g.Wait()

	okCount, warnCount, critCount, unknownCount, unverifiedCount := 0, 0, 0, 0, 0
	for _, res := range orderedResults {
		switch res.Status {
		case model.StatusOK:
			okCount++
		case model.StatusWarn:
			warnCount++
		case model.StatusCritical:
			critCount++
		case model.StatusUnverified:
			unverifiedCount++
		default:
			unknownCount++
		}
	}

	return &EngineResult{
		Results:         orderedResults,
		Duration:        time.Since(startTime),
		Total:           len(orderedResults),
		OKCount:         okCount,
		WarnCount:       warnCount,
		CritCount:       critCount,
		UnknownCount:    unknownCount,
		UnverifiedCount: unverifiedCount,
	}, nil
}

func evaluateDryRunCredentials(targetID string, provider providers.Provider, isNamed bool, cfg config.ProviderConfig, r *config.SecretResolver) (bool, []string) {
	if readiness, missing, ok := config.EvaluateTargetCredentials(targetID, provider.ID(), isNamed, cfg, r); ok {
		return readiness.Status == "ready", missing
	}
	if hasExplicitOverrideFields(cfg) {
		return allExplicitOverrideEnvsSet(cfg, r), nil
	}
	return provider.Detect(r), nil
}

func hasExplicitOverrideFields(cfg config.ProviderConfig) bool {
	for _, key := range []string{
		cfg.APIKeyEnv,
		cfg.UsernameEnv,
		cfg.TokenEnv,
		cfg.SecretKeyEnv,
		cfg.AccountSIDEnv,
		cfg.AuthTokenEnv,
		cfg.ConsumerKeyEnv,
		cfg.ConsumerSecretEnv,
	} {
		if strings.TrimSpace(key) != "" {
			return true
		}
	}
	return false
}

func allExplicitOverrideEnvsSet(cfg config.ProviderConfig, r *config.SecretResolver) bool {
	if r == nil {
		return false
	}
	hasOverride := false
	for _, key := range []string{
		cfg.APIKeyEnv,
		cfg.UsernameEnv,
		cfg.TokenEnv,
		cfg.SecretKeyEnv,
		cfg.AccountSIDEnv,
		cfg.AuthTokenEnv,
		cfg.ConsumerKeyEnv,
		cfg.ConsumerSecretEnv,
	} {
		clean := strings.TrimSpace(key)
		if clean == "" {
			continue
		}
		hasOverride = true
		if r.Get(clean) == "" {
			return false
		}
	}
	return hasOverride
}
