//go:build unix

package secretfile

import (
	"errors"
	"io"
	"os"
	"syscall"
)

func read(path string, limit int, secret bool) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) // #nosec G304 -- the path is the operator-named key file; it is opened O_NOFOLLOW and its owner and mode are checked after the open
	if err != nil {
		return nil, errors.New("secretfile: cannot open the file (a symbolic link is refused)")
	}
	defer func() { _ = f.Close() }() // read-only: a close error changes nothing
	info, err := f.Stat()
	if err != nil {
		return nil, errors.New("secretfile: cannot stat the file")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("secretfile: not a regular file")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return nil, errors.New("secretfile: the owner of the file cannot be read")
	}
	if secret {
		if int64(st.Uid) != int64(os.Geteuid()) {
			return nil, errors.New("secretfile: the file is owned by another user")
		}
		if info.Mode().Perm() != os.FileMode(syscall.S_IRUSR) {
			return nil, errors.New("secretfile: the mode is not 0400")
		}
	} else if info.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("secretfile: the file is writable by its group or by others")
	}
	if info.Size() > int64(limit) {
		return nil, errors.New("secretfile: the file is larger than the limit")
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, errors.New("secretfile: cannot read the file")
	}
	if len(raw) > limit {
		return nil, errors.New("secretfile: the file is larger than the limit")
	}
	return raw, nil
}
