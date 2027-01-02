//go:build !unix

package secretfile

func read(string, int, bool) ([]byte, error) { return nil, ErrUnsupported }
