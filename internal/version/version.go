// Package version exposes the build version.
package version

// Version is overridden at build time:
//
//	-ldflags "-X bug-vault/internal/version.Version=1.2.3"
var Version = "0.1.0-dev"
