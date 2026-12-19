package services

import (
	"errors"
	"sync"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
)

// PluginService manages registered Bug Vault plugins and their enabled state.
type PluginService struct {
	mu      sync.Mutex
	dataDir string
}

// NewPluginService constructs a PluginService bound to app dataDir.
func NewPluginService(dataDir string) *PluginService {
	return &PluginService{dataDir: dataDir}
}

// List returns all registered plugins with their persisted enabled state.
func (s *PluginService) List() []plugins.Plugin {
	s.mu.Lock()
	defer s.mu.Unlock()
	return plugins.List(s.dataDir)
}

// SetEnabled enables or disables a registered plugin by ID.
func (s *PluginService) SetEnabled(id string, enabled bool) ([]plugins.Plugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := plugins.SetEnabled(s.dataDir, id, enabled)
	if err != nil {
		if errors.Is(err, plugins.ErrUnknownPlugin) {
			return nil, apperr.New(apperr.KindNotFound, err.Error())
		}
		return nil, apperr.New(apperr.KindIO, err.Error())
	}
	return list, nil
}
