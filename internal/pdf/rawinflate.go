package pdf

import (
	"bytes"
	"compress/flate"
	"io"
)

func rawInflate(b []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(b))
	defer func() { _ = r.Close() }()
	out, err := io.ReadAll(io.LimitReader(r, MaxDecoded))
	if err != nil && len(out) > 0 {
		return out, nil
	}
	return out, err
}
