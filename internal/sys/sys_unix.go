// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

//go:build linux || darwin

package sys

import (
	"os"
	"syscall"
)

func lockFile(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			return err
		}
	}
}

func unlockFile(f *os.File) { syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

func diskFree(dir string) *uint64 {
	var s syscall.Statfs_t
	if syscall.Statfs(dir, &s) != nil {
		return nil
	}
	return ptr(uint64(s.Bavail) * uint64(s.Bsize))
}
