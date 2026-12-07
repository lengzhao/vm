package deployment

import (
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

const DeploymentVersion = 1

const CodeDeploymentConflict capprotocol.ErrorCode = "DEPLOYMENT_CONFLICT"

// DeploymentInput is explicit address-domain data, not authentication or nonce accounting.
type DeploymentInput struct {
	ChainID string          `json:"chain_id"`
	Sender  caphost.Address `json:"sender"`
	Nonce   uint64          `json:"nonce"`
	Salt    [32]byte        `json:"salt"`
}

// DeploymentRecord binds a deployed address to its input and immutable artifact.
type DeploymentRecord struct {
	Version        int             `json:"version"`
	Input          DeploymentInput `json:"input"`
	ArtifactSHA256 string          `json:"artifact_sha256"`
}
