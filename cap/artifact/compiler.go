package artifact

import (
	"time"

	"github.com/lengzhao/vm/cap/abi"
	capgas "github.com/lengzhao/vm/cap/gas"
)

// Artifact 编译后的合约
type Artifact struct {
	ManifestSHA256  string
	Manifest        *ArtifactManifest
	ExecutablePath  string `json:"-"`
	SourcePolicy    string
	Guarantees      PolicyGuarantees
	ProtocolVersion int
	ABI             *abi.ABI
	GasProfile      *capgas.GasProfile
	CompileTime     time.Time
	SourceHash      string
}
