// Package services contains the thin, UI-facing layer bound to Wails.
//
// Methods here only validate input, call internal/core and return errors as
// *apperr.Error. They contain no business logic.
package services

import (
	"runtime"

	"bug-vault/internal/core"
	"bug-vault/internal/version"
)

// AppInfo describes the running application.
type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	OS      string `json:"os"`
}

// AppService exposes general application information to the UI.
type AppService struct{}

// NewAppService creates an AppService.
func NewAppService() *AppService { return &AppService{} }

// Info returns the application name, version and host OS. It exists in the
// foundation to prove the typed Go -> UI bridge end to end.
func (s *AppService) Info() (AppInfo, error) {
	return AppInfo{
		Name:    core.AppName(),
		Version: version.Version,
		OS:      runtime.GOOS,
	}, nil
}
