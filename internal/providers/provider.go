package providers

import (
	"context"
	"net/http"
	"sync"

	"github.com/ClayMichael2004/apipulse/internal/config"
	"github.com/ClayMichael2004/apipulse/internal/model"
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
