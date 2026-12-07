package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	capartifact "github.com/lengzhao/vm/cap/artifact"
)

var ErrSizeLimit = errors.New("artifact exceeds byte limit")

// ReadValidated returns a private, bounded byte snapshot after checking both
// metadata and executable content. It never caches trust in a mutable path.
func ReadValidated(ctx context.Context, a *capartifact.Artifact, limit int64) ([]byte, error) {
	if err := validateMetadata(ctx, a); err != nil {
		return nil, err
	}
	if limit <= 0 || uint64(limit) >= uint64(^uint(0)>>1) {
		return nil, fmt.Errorf("invalid artifact byte limit")
	}
	f, err := openExecutable(a.ExecutablePath)
	if err != nil {
		return nil, integrity("read artifact executable", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, integrity("stat artifact executable", err)
	}
	if info.Size() > limit {
		return nil, ErrSizeLimit
	}
	data := make([]byte, 0, int(info.Size()))
	h := sha256.New()
	buffer := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// One extra byte detects growth after Stat without reading unbounded data.
		n, readErr := f.Read(buffer[:min(int64(len(buffer)), limit-int64(len(data))+1)])
		if int64(len(data))+int64(n) > limit {
			return nil, ErrSizeLimit
		}
		data = append(data, buffer[:n]...)
		_, _ = h.Write(buffer[:n])
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, integrity("read artifact executable", readErr)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != a.Manifest.BinarySHA256 {
		return nil, integrity("artifact binary digest mismatch", nil)
	}
	return data, nil
}
