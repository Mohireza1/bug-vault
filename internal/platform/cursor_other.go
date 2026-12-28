//go:build !windows

package platform

// EnsureCursorVisible is a Windows-only workaround for the WebView2 hidden
// cursor bug; on other platforms it is a no-op.
func EnsureCursorVisible() bool {
	return false
}
