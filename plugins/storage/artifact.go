package storage

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	integrity "github.com/lengzhao/vm/plugins/artifact"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var _ capartifact.Reader = (*Store)(nil)
var _ capartifact.Publisher = (*Store)(nil)

func validArtifactID(id string) bool {
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == 32 && strings.ToLower(id) == id
}
func (s *Store) PutArtifact(ctx context.Context, a *capartifact.Artifact) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publishCode(ctx, a)
}
func (s *Store) publishCode(ctx context.Context, a *capartifact.Artifact) (string, error) {
	if err := integrity.Validate(ctx, a); err != nil {
		return "", err
	}
	id := a.ManifestSHA256
	if !validArtifactID(id) {
		return "", fmt.Errorf("invalid artifact ID")
	}
	root := filepath.Join(s.storageDir, ".artifacts")
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	target := filepath.Join(root, id)
	if _, err := os.Lstat(target); err == nil {
		_, err = s.loadCode(ctx, id)
		return id, err
	} else if !os.IsNotExist(err) {
		return "", err
	}
	stage, err := os.MkdirTemp(root, ".publish-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	bytes, err := readFile(ctx, a.ExecutablePath)
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(stage, "artifact"), bytes, 0755); err != nil {
		return "", err
	}
	copy := *a
	copy.ExecutablePath = filepath.Join(stage, "artifact")
	if err = integrity.Validate(ctx, &copy); err != nil {
		return "", err
	}
	copy.ExecutablePath = ""
	data, err := json.Marshal(&copy)
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(stage, "code.json"), data, 0644); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = os.Rename(stage, target); err != nil {
		if _, check := s.loadCode(ctx, id); check != nil {
			return "", fmt.Errorf("publish code: %w", check)
		}
	}
	return id, nil
}
func (s *Store) loadCode(ctx context.Context, id string) (*capartifact.Artifact, error) {
	if !validArtifactID(id) {
		return nil, fmt.Errorf("invalid artifact ID")
	}
	dir := filepath.Join(s.storageDir, ".artifacts", id)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("code directory required")
	}
	data, err := readFile(ctx, filepath.Join(dir, "code.json"))
	if err != nil {
		return nil, err
	}
	var a capartifact.Artifact
	if err = json.Unmarshal(data, &a); err != nil {
		return nil, err
	}
	a.ExecutablePath = filepath.Join(dir, "artifact")
	if a.ManifestSHA256 != id {
		return nil, fmt.Errorf("artifact identity mismatch")
	}
	if err = integrity.Validate(ctx, &a); err != nil {
		return nil, err
	}
	return &a, nil
}
func (s *Store) Describe(ctx context.Context, id string) (capartifact.Descriptor, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, err := s.loadCode(ctx, id)
	if err != nil {
		return capartifact.Descriptor{}, err
	}
	return capartifact.Descriptor{ID: id, Manifest: *a.Manifest, ABI: a.ABI, GasProfile: a.GasProfile, SourcePolicy: a.SourcePolicy, Guarantees: a.Guarantees, ProtocolVersion: a.ProtocolVersion, SourceHash: a.SourceHash}, nil
}

type contextFile struct {
	*os.File
	ctx context.Context
}

func (f *contextFile) Read(b []byte) (int, error) { return (&contextReader{f.ctx, f.File}).Read(b) }
func (s *Store) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, err := s.loadCode(ctx, id)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(a.ExecutablePath)
	if err != nil {
		return nil, err
	}
	return &contextFile{f, ctx}, nil
}
