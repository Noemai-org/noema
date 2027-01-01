//go:build unix

package keydir

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// readPublic opens path without following a link and without blocking on a special file, checks the open descriptor (a regular file, owned by the effective user or by root, writable by
// its owner alone) and reads at most limit bytes. One descriptor serves every check and the read, so a swap of the path after the open cannot change what is read. A public key is not
// secret, but whoever can write it chooses what Execution accepts, so the group and the world may not (INV-03). The error never holds the content.
func readPublic(path string, limit int) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) // #nosec G304 -- the path is the operator-named key file; it is opened O_NOFOLLOW and its owner and mode are checked after the open
	if err != nil {
		return nil, errors.New("cannot open the file (a symbolic link is refused)")
	}
	defer func() { _ = f.Close() }() // read-only: a close error changes nothing
	info, err := f.Stat()
	if err != nil {
		return nil, errors.New("cannot stat the file")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return nil, errors.New("the owner of the file cannot be read")
	}
	if int64(st.Uid) != int64(os.Geteuid()) && st.Uid != 0 {
		return nil, errors.New("the file is owned by another user")
	}
	if info.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("the file is writable by its group or by anyone")
	}
	if info.Size() > int64(limit) {
		return nil, errors.New("too large")
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, errors.New("cannot read the file")
	}
	if len(raw) > limit {
		return nil, errors.New("too large")
	}
	return raw, nil
}
