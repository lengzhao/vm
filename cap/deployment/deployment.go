package deployment

import (
	capartifact "github.com/lengzhao/vm/cap/artifact"
)

type DeploymentRequest struct {
	Artifact *capartifact.Artifact
	Input    DeploymentInput
}
