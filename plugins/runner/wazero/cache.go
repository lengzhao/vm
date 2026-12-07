package wasm

import (
	"context"
	"errors"
	"sync"

	"github.com/tetratelabs/wazero"

	execution "github.com/lengzhao/vm/plugins/hostprotocol"
)

type compiledCode struct {
	digest   string
	cache    wazero.CompilationCache
	gate     chan struct{}
	refs     int
	resident bool
}

const residentArtifacts = 4

// Retain a small working set in LRU order. Evicted code stays indexed while in
// use, so reacquiring it cannot create duplicate compilation caches.
type compilationCaches struct {
	mu       sync.Mutex
	resident []*compiledCode
	entries  map[string]*compiledCode
	changed  chan struct{}
	stopping bool
	closeErr error
}

func (r *Runner) acquireCache(ctx context.Context, digest string) (*compiledCode, func() error, error) {
	c := &r.code
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := execution.Interruption(ctx); err != nil {
		return nil, nil, err
	}
	if c.stopping {
		return nil, nil, failure("WASI runner stopped", nil)
	}
	entry := c.entries[digest]
	if entry != nil && entry.resident {
		for i, cached := range c.resident {
			if cached == entry {
				c.resident = append(c.resident[:i], c.resident[i+1:]...)
				break
			}
		}
	} else if len(c.resident) == residentArtifacts {
		old := c.resident[0]
		copy(c.resident, c.resident[1:])
		c.resident[len(c.resident)-1] = nil
		c.resident = c.resident[:len(c.resident)-1]
		old.resident = false
		if old.refs == 0 {
			if err := c.close(old); err != nil {
				return nil, nil, failure("close WASI compilation cache", err)
			}
		}
	}
	if entry == nil {
		entry = &compiledCode{digest: digest, cache: wazero.NewCompilationCache(), gate: make(chan struct{}, 1)}
		if c.entries == nil {
			c.entries = make(map[string]*compiledCode)
		}
		c.entries[digest] = entry
	}
	entry.resident = true
	c.resident = append(c.resident, entry)
	if c.changed == nil {
		c.changed = make(chan struct{})
	}
	entry.refs++
	return entry, func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		entry.refs--
		var err error
		if entry.refs == 0 && (c.stopping || !entry.resident) {
			err = c.close(entry)
		}
		close(c.changed)
		c.changed = make(chan struct{})
		return err
	}, nil
}

// close runs under mu, only after the last runtime using this entry has closed.
func (c *compilationCaches) close(entry *compiledCode) error {
	err := entry.cache.Close(context.Background())
	c.closeErr = errors.Join(c.closeErr, err)
	delete(c.entries, entry.digest)
	return err
}

func (r *Runner) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c := &r.code
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopping = true
	c.resident = nil
	for _, entry := range c.entries {
		entry.resident = false
		if entry.refs == 0 {
			c.close(entry)
		}
	}
	for len(c.entries) > 0 {
		changed := c.changed
		c.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
		}
		c.mu.Lock()
		if err := ctx.Err(); err != nil {
			return errors.Join(c.closeErr, err)
		}
	}
	return c.closeErr
}

func (c *compiledCode) compile(ctx context.Context, runtime wazero.Runtime, data []byte) (wazero.CompiledModule, error) {
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.gate }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return runtime.CompileModule(ctx, data)
}
