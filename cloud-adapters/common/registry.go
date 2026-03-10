package common

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// AdapterRegistry is a thread-safe registry of CloudAdapter implementations,
// keyed by CloudProvider. It provides lifecycle management for all registered
// adapters including bulk initialization and teardown.
type AdapterRegistry struct {
	mu       sync.RWMutex
	adapters map[CloudProvider]CloudAdapter
}

// NewAdapterRegistry creates an empty, ready-to-use adapter registry.
func NewAdapterRegistry() *AdapterRegistry {
	return &AdapterRegistry{
		adapters: make(map[CloudProvider]CloudAdapter),
	}
}

// Register adds a CloudAdapter to the registry. If an adapter for the same
// provider is already registered, an error is returned. Callers should register
// adapters before calling InitializeAll.
func (r *AdapterRegistry) Register(adapter CloudAdapter) error {
	if adapter == nil {
		return fmt.Errorf("cloud adapter registry: cannot register nil adapter")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	provider := adapter.Provider()
	if _, exists := r.adapters[provider]; exists {
		return fmt.Errorf("cloud adapter registry: adapter already registered for provider %q", provider)
	}

	r.adapters[provider] = adapter
	return nil
}

// Get retrieves the adapter for the given provider. The second return value
// indicates whether an adapter was found.
func (r *AdapterRegistry) Get(provider CloudProvider) (CloudAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	adapter, ok := r.adapters[provider]
	return adapter, ok
}

// List returns all registered provider identifiers in sorted order.
func (r *AdapterRegistry) List() []CloudProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	providers := make([]CloudProvider, 0, len(r.adapters))
	for p := range r.adapters {
		providers = append(providers, p)
	}

	sort.Slice(providers, func(i, j int) bool {
		return providers[i] < providers[j]
	})

	return providers
}

// InitializeAll calls Initialize on every registered adapter whose provider
// appears in the configs map. Adapters without a matching config entry are
// skipped. If any adapter fails to initialize, the error is returned
// immediately and already-initialized adapters are left running (callers
// should invoke CloseAll to clean up).
func (r *AdapterRegistry) InitializeAll(ctx context.Context, configs map[CloudProvider]AdapterConfig) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for provider, adapter := range r.adapters {
		cfg, ok := configs[provider]
		if !ok {
			continue
		}

		if err := adapter.Initialize(ctx, cfg); err != nil {
			return fmt.Errorf("cloud adapter registry: failed to initialize %q adapter: %w", provider, err)
		}
	}

	return nil
}

// CloseAll calls Close on every registered adapter and collects any errors.
// It always attempts to close all adapters even if some fail.
func (r *AdapterRegistry) CloseAll() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var errs []error
	for provider, adapter := range r.adapters {
		if err := adapter.Close(); err != nil {
			errs = append(errs, fmt.Errorf("cloud adapter registry: failed to close %q adapter: %w", provider, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("cloud adapter registry: %d adapter(s) failed to close: %v", len(errs), errs)
	}

	return nil
}
