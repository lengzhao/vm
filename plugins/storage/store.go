package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

// Store keeps immutable code and address bindings in separate namespaces.
type Store struct {
	storageDir string
	mu         sync.RWMutex
}

func NewStore(dir string) (*Store, error) {
	if dir == "" {
		dir = "./contracts"
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(absolute, 0755); err != nil {
		return nil, err
	}
	return &Store{storageDir: absolute}, nil
}

type binding struct {
	Address    string                          `json:"address"`
	ArtifactID string                          `json:"artifact_id"`
	Deployment *capdeployment.DeploymentRecord `json:"deployment"`
}

func (s *Store) addressPath(address string) (string, error) {
	if address == "" || address == "." || address == ".." || filepath.Base(address) != address {
		return "", fmt.Errorf("invalid address")
	}
	return filepath.Join(s.storageDir, "deployments", address+".json"), nil
}
func validateBinding(address string, c *capcontract.Contract) error {
	if c == nil || c.Artifact == nil || c.Deployment == nil {
		return fmt.Errorf("complete contract required")
	}
	if c.Address != address {
		return fmt.Errorf("contract address mismatch")
	}
	if c.Deployment.Version != capdeployment.DeploymentVersion || c.Deployment.ArtifactSHA256 != c.ManifestSHA256 {
		return fmt.Errorf("deployment artifact mismatch")
	}
	return nil
}
func (s *Store) Create(ctx context.Context, address string, c *capcontract.Contract) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.addressPath(address)
	if err != nil {
		return err
	}
	if err = validateBinding(address, c); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if exists, err := s.existingRecord(ctx, address, c); exists || err != nil {
		return err
	}
	id, err := s.publishCode(ctx, c.Artifact)
	if err != nil {
		return err
	}
	record := binding{address, id, c.Deployment}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err = publishFile(ctx, path, data); err == nil {
		return nil
	} else if !os.IsExist(err) {
		return err
	}
	exists, err := s.existingRecord(ctx, address, c)
	if err == nil && !exists {
		return executionError(capdeployment.CodeDeploymentConflict, "competing deployment disappeared", nil)
	}
	return err
}

// existingRecord checks the immutable binding before publishing any code. A
// missing or damaged referenced artifact is a conflict, never a repair request.
func (s *Store) existingRecord(ctx context.Context, address string, c *capcontract.Contract) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	path, err := s.addressPath(address)
	if err != nil {
		return false, err
	}
	if _, err = os.Lstat(path); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	existing, err := s.get(ctx, address)
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		return true, executionError(capdeployment.CodeDeploymentConflict, "existing deployment is invalid", err)
	}
	if existing.ManifestSHA256 != c.ManifestSHA256 || *existing.Deployment != *c.Deployment {
		return true, executionError(capdeployment.CodeDeploymentConflict, "address already bound", nil)
	}
	return true, nil
}

func (s *Store) Get(ctx context.Context, address string) (*capcontract.Contract, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.get(ctx, address)
}
func (s *Store) get(ctx context.Context, address string) (*capcontract.Contract, error) {
	path, err := s.addressPath(address)
	if err != nil {
		return nil, err
	}
	data, err := readFile(ctx, path)
	if err != nil {
		return nil, err
	}
	var r binding
	if err = json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	code, err := s.loadCode(ctx, r.ArtifactID)
	if err != nil {
		return nil, err
	}
	c := &capcontract.Contract{Address: r.Address, Deployment: r.Deployment, Artifact: code}
	if err = validateBinding(address, c); err != nil {
		return nil, err
	}
	return c, nil
}
func executionError(code capprotocol.ErrorCode, message string, cause error) error {
	return &capprotocol.ExecutionError{Code: code, Message: message, Cause: cause}
}
func readFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("record must be regular")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(&contextReader{ctx, f})
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(b)
	if e := r.ctx.Err(); e != nil {
		return n, e
	}
	return n, err
}

// A hard link publishes a complete file without replacing any existing name.
func publishFile(ctx context.Context, path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".publish-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

var _ capcontract.ContractStore = (*Store)(nil)
