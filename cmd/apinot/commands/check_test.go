package commands

import (
	"testing"

	"github.com/ClayMichael2004/apinot/internal/engine"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/translator"
)

func TestEvaluateCIExitCode(t *testing.T) {
	zeroRes := &engine.EngineResult{Total: 0}
	okRes := &engine.EngineResult{Total: 1, OKCount: 1, Results: []model.ProviderResult{{ID: "a"}}}
	warnRes := &engine.EngineResult{Total: 1, WarnCount: 1, Results: []model.ProviderResult{{ID: "a"}}}
	critRes := &engine.EngineResult{Total: 1, CritCount: 1, Results: []model.ProviderResult{{ID: "a"}}}

	// Zero providers under gate mode must exit 1 (never false-green)
	if code := evaluateCIExitCode(zeroRes, true, ""); code != 1 {
		t.Fatalf("expected exit 1 on 0 providers with --strict, got %d", code)
	}
	if code := evaluateCIExitCode(zeroRes, false, "critical"); code != 1 {
		t.Fatalf("expected exit 1 on 0 providers with --fail-on=critical, got %d", code)
	}

	// OK always exits 0
	if code := evaluateCIExitCode(okRes, true, ""); code != 0 {
		t.Fatalf("expected exit 0 on OK, got %d", code)
	}

	// WARN exits 2 under --strict or --fail-on=warn, but 0 under --fail-on=critical
	if code := evaluateCIExitCode(warnRes, true, ""); code != 2 {
		t.Fatalf("expected exit 2 on WARN with --strict, got %d", code)
	}
	if code := evaluateCIExitCode(warnRes, false, "warn"); code != 2 {
		t.Fatalf("expected exit 2 on WARN with --fail-on=warn, got %d", code)
	}
	if code := evaluateCIExitCode(warnRes, true, "critical"); code != 0 {
		t.Fatalf("expected exit 0 on WARN with --fail-on=critical, got %d", code)
	}

	// CRITICAL always exits 1 under gate mode
	if code := evaluateCIExitCode(critRes, true, "critical"); code != 1 {
		t.Fatalf("expected exit 1 on CRITICAL, got %d", code)
	}

	// Non-gate mode exits 0
	if code := evaluateCIExitCode(critRes, false, ""); code != 0 {
		t.Fatalf("expected exit 0 when neither strict nor fail-on set, got %d", code)
	}
}

func TestEvaluateCIExitCodeUnknownAndFilterNormalization(t *testing.T) {
	unkRes := &engine.EngineResult{Total: 1, UnknownCount: 1, Results: []model.ProviderResult{{ID: "a", Status: model.StatusUnknown}}}
	if code := evaluateCIExitCode(unkRes, true, ""); code != 2 {
		t.Fatalf("expected exit 2 on UNKNOWN under --strict, got %d", code)
	}
	if code := evaluateCIExitCode(unkRes, false, "critical"); code != 0 {
		t.Fatalf("expected exit 0 on UNKNOWN under --fail-on=critical, got %d", code)
	}

	r := translator.Rule{ID: "at_invalid_sender_id", Provider: "Africa's Talking (SMS)", Title: "statusCode 402"}
	if !filterMatchesRule("africas", normalizeExplainToken("africas"), r) {
		t.Fatalf("expected normalized --list filter 'africas' to match Africa's Talking")
	}
	if !filterMatchesRule("at", normalizeExplainToken("at"), r) {
		t.Fatalf("expected alias 'at' to match Africa's Talking")
	}

	paystackRule := translator.Rule{ID: "paystack_rate_limit", Provider: "Paystack", Title: "HTTP 429 Too Many Requests"}
	if filterMatchesRule("at", normalizeExplainToken("at"), paystackRule) {
		t.Fatalf("alias 'at' must not match Paystack rules via 'rate' substring")
	}

	// Count exact AT rules matched by 'at'
	atCount := 0
	for _, coreRule := range translator.GetCoreRules() {
		if filterMatchesRule("at", normalizeExplainToken("at"), coreRule) {
			atCount++
		}
	}
	if atCount != 24 {
		t.Fatalf("expected exact 24 Africa's Talking rules for --list at, got %d", atCount)
	}

	if !isShortNumericCode("405") || !isShortNumericCode("2") || isShortNumericCode("21211") || isShortNumericCode("abc") {
		t.Fatalf("isShortNumericCode returned unexpected result")
	}

	// Ensure -s is bound to --strict on both check and watch (never --save)
	if f := checkCmd.Flags().ShorthandLookup("s"); f == nil || f.Name != "strict" {
		t.Fatalf("expected -s on check to map to strict, got %v", f)
	}
	if f := watchCmd.Flags().ShorthandLookup("s"); f == nil || f.Name != "strict" {
		t.Fatalf("expected -s on watch to map to strict, got %v", f)
	}
}
