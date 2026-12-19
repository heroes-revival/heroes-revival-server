// Package testutil has small helpers shared by tests.
package testutil

import (
	"os"
	"testing"
	"time"
)

// TempDir is like t.TempDir, but keeps retrying the cleanup for a moment.
// On Windows, antivirus and search indexing briefly hold freshly written
// files, which makes the standard cleanup fail at random.
func TempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "revival-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 40; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Logf("could not remove %s; it is safe to delete by hand", dir)
	})
	return dir
}
