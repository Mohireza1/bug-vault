package services

import (
	"sync"
	"time"

	"bug-vault/internal/apperr"
	"bug-vault/internal/core/plugins"
	"bug-vault/internal/core/stats"
)

// StatsService exposes optional local QA gamification stats (streaks, XP,
// levels, badges) gated by the `qa-stats` plugin.
type StatsService struct {
	mu      sync.Mutex
	dataDir string
}

// NewStatsService constructs a StatsService bound to app dataDir.
func NewStatsService(dataDir string) *StatsService {
	return &StatsService{dataDir: dataDir}
}

func (s *StatsService) requireEnabled() error {
	if !plugins.IsEnabled(s.dataDir, plugins.IDStats) {
		return apperr.New(apperr.KindInvalid, "QA Stats plugin is disabled (enable it in Settings → Plugins)")
	}
	return nil
}

// GetSnapshot returns the current local QA stats snapshot.
func (s *StatsService) GetSnapshot() (stats.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireEnabled(); err != nil {
		return stats.Snapshot{}, err
	}
	return stats.Load(s.dataDir), nil
}

// RecordEvent records a QA action event and returns the updated snapshot.
func (s *StatsService) RecordEvent(event string) (stats.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireEnabled(); err != nil {
		return stats.Snapshot{}, err
	}
	snap, err := stats.RecordEvent(s.dataDir, event, time.Now())
	if err != nil {
		return stats.Snapshot{}, apperr.New(apperr.KindInvalid, err.Error())
	}
	return snap, nil
}

// Reset clears all local QA stats.
func (s *StatsService) Reset() (stats.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireEnabled(); err != nil {
		return stats.Snapshot{}, err
	}
	snap, err := stats.Reset(s.dataDir)
	if err != nil {
		return stats.Snapshot{}, apperr.New(apperr.KindIO, err.Error())
	}
	return snap, nil
}
