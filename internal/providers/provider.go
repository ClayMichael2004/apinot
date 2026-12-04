package providers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
)

// CheckContext encapsulates all resources needed to perform an API check.
type CheckContext struct {
	Ctx      context.Context
	Client   *http.Client
	Resolver *config.SecretResolver
	Config   config.ProviderConfig
}

// Provider is the contract all service adapters must satisfy.
type Provider interface {
	ID() string
	Name() string
	Category() string
	Mode() model.ProviderMode

	// Detect returns true if credentials exist in the resolver or host env
	Detect(resolver *config.SecretResolver) bool

	// Check executes the query and returns a normalized ProviderResult
	Check(cc *CheckContext) (*model.ProviderResult, error)
}

var (
	registryLock sync.RWMutex
	registry     = make(map[string]Provider)
	order        = []string{}
)

// Register adds a provider to the global registry.
func Register(p Provider) {
	registryLock.Lock()
	defer registryLock.Unlock()

	id := p.ID()
	if _, exists := registry[id]; !exists {
		order = append(order, id)
	}
	registry[id] = p
}

// GetAll returns all registered providers in registration order.
func GetAll() []Provider {
	registryLock.RLock()
	defer registryLock.RUnlock()

	list := make([]Provider, 0, len(order))
	for _, id := range order {
		list = append(list, registry[id])
	}
	return list
}

// Get finds a provider by ID.
func Get(id string) (Provider, bool) {
	registryLock.RLock()
	defer registryLock.RUnlock()

	p, ok := registry[id]
	return p, ok
}

// EvaluateNumericThreshold scores an account balance or credit quantity against warn/critical floors.
func EvaluateNumericThreshold(label string, amount, warn, crit float64, hasCrit bool) (model.StatusLevel, string, *float64, *float64) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return model.StatusUnknown, fmt.Sprintf("%s returned a non-finite balance value", label), nil, nil
	}

	var warnPtr, critPtr *float64
	if warn > 0 {
		w := warn
		warnPtr = &w
	}
	if hasCrit {
		c := crit
		critPtr = &c
	}

	if amount <= 0 {
		return model.StatusCritical, fmt.Sprintf("%s balance depleted", label), warnPtr, critPtr
	}
	if hasCrit && amount <= crit {
		return model.StatusCritical, fmt.Sprintf("%s at or below critical threshold (%.2f)", label, crit), warnPtr, critPtr
	}
	if warn > 0 && amount < warn {
		return model.StatusWarn, fmt.Sprintf("%s below warning threshold (%.2f)", label, warn), warnPtr, critPtr
	}
	return model.StatusOK, "", warnPtr, critPtr
}

// TruncateErrorSnippet collapses excess whitespace and bounds raw HTTP error bodies for readable diagnostics.
func TruncateErrorSnippet(body []byte, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(string(body)), " ")
	if maxRunes <= 0 {
		maxRunes = 280
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	return string(runes[:maxRunes]) + "..."
}

// StatusSeverity ranks StatusLevel for multi-wallet worst-status aggregation.
func StatusSeverity(s model.StatusLevel) int {
	switch s {
	case model.StatusCritical:
		return 3
	case model.StatusWarn:
		return 2
	case model.StatusUnknown:
		return 1
	default:
		return 0
	}
}
