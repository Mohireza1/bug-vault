package vault

import (
	"os"

	"bug-vault/internal/platform"
)

// writeFileAtomic writes data to path via a unique temp file in the same
// directory followed by rename, cleaning up the temp file on any error.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	return platform.WriteFileAtomic(path, data, perm)
}
