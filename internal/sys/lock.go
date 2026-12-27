// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package sys

import "os"

// WithLock runs fn while holding an exclusive, cross-process lock. The operating
// system drops the lock when the holder dies, so a crash cannot block anyone.
func WithLock(path string, fn func() error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := lockFile(f); err != nil {
		return err
	}
	defer unlockFile(f)
	return fn()
}
