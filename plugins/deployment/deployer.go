// Package deployment assigns deterministic contract addresses and applies deployment rules.
package deployment

import (
	"context"
	"fmt"

	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type Deployer struct {
	creator   capcontract.ContractCreator
	validator cappolicy.ArtifactValidator
}

func NewDeployer(c capcontract.ContractCreator, v cappolicy.ArtifactValidator) (*Deployer, error) {
	if c == nil || v == nil {
		return nil, fmt.Errorf("deployment creator and artifact validator required")
	}
	return &Deployer{creator: c, validator: v}, nil
}
func (d *Deployer) Deploy(ctx context.Context, req capdeployment.DeploymentRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if req.Artifact == nil {
		return "", fmt.Errorf("contract cannot be nil")
	}
	// Validate the producer's artifact before deriving a new deployed snapshot.
	if err := d.validator.ValidateArtifact(ctx, req.Artifact); err != nil {
		return "", err
	}
	address, err := DeriveAddress(req.Input, req.Artifact.ManifestSHA256)
	if err != nil {
		return "", err
	}
	snapshot := capcontract.Contract{Address: address, Artifact: req.Artifact, Deployment: &capdeployment.DeploymentRecord{Version: capdeployment.DeploymentVersion, Input: req.Input, ArtifactSHA256: req.Artifact.ManifestSHA256}}
	if err := ValidateRecord(&snapshot); err != nil {
		return "", err
	}
	if err := d.creator.Create(ctx, address, &snapshot); err != nil {
		return "", fmt.Errorf("failed to create contract: %w", err)
	}
	return address, nil
}
