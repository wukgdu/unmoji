//go:build !windows

package platform

import "golang.org/x/sys/unix"

// FreeSpace returns the bytes available to the user in the filesystem that
// holds path.
func FreeSpace(path string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}
