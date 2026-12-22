package services

import "bug-vault/internal/core/plugins"

// PluginProvider is implemented by every first-party backend plugin service.
type PluginProvider interface {
	PluginID() string
}

// PluginID returns the plugin identifier for RunnerService.
func (s *RunnerService) PluginID() string { return plugins.IDTestRunner }

// PluginID returns the plugin identifier for QaseService.
func (s *QaseService) PluginID() string { return plugins.IDQase }

// PluginID returns the plugin identifier for GitService.
func (s *GitService) PluginID() string { return plugins.IDGit }

// PluginID returns the plugin identifier for StatsService.
func (s *StatsService) PluginID() string { return plugins.IDStats }

// PluginServices returns all first-party plugin services bound to dataDir.
func PluginServices(dataDir string) []PluginProvider {
	return []PluginProvider{
		NewRunnerService(dataDir),
		NewQaseService(dataDir),
		NewGitService(dataDir),
		NewStatsService(dataDir),
	}
}
