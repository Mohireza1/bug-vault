// Package core holds pure application logic.
//
// It must never import Wails or anything UI-related, so it stays fast to
// compile and trivially testable with plain `go test`.
package core

// AppName returns the product name. Placeholder proving core is wired into the
// service layer; real domain modules (vault, git, tests...) are added later.
func AppName() string { return "Bug Vault" }
