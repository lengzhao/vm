package assembly

import (
	"time"

	"github.com/lengzhao/vm/cap/builder"
)

// Options selects the standard application graph; individual plugin graphs remain explicit.
type Options struct {
	Target               builder.Target
	MaxCallDepth         int // 0 uses 8; valid explicit range 1–32.
	MaxGasLimit          uint64
	EnableSecurityChecks bool
	// RequireDeterminism enforces the versioned source profile, independently of EnableSecurityChecks.
	RequireDeterminism bool
	EnableGasMetering  bool
	ExecutionTimeout   time.Duration
	ContractStorageDir string
}
