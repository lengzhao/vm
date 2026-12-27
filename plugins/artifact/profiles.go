package artifact

import (
	"encoding/json"

	capartifact "github.com/lengzhao/vm/cap/artifact"
)

// ProfileIDs derives source-independent IDs from a validated artifact.
// Never include the input, generated code, per-contract ABI or gas usage.
func ProfileIDs(a *capartifact.Artifact) (compilerID, runtimeID string) {
	m := a.Manifest
	b := m.Build
	runtimeRules, _ := json.Marshal(struct {
		Runtime, Dependencies, Gas, Host string
		Protocol                         int
	}{b.RuntimeVersion, b.RuntimeSHA256, b.GasVersion, "object-view-frames-v1", m.ProtocolVersion})
	runtimeID = Digest(append([]byte("vm/runtime/v1\x00"), runtimeRules...))
	compilerRules, _ := json.Marshal(struct {
		Pipeline, Policy, Runtime, Linker string
		Guarantees                        capartifact.PolicyGuarantees
		Toolchain                         capartifact.ArtifactToolchain
		ABI, Manifest                     int
	}{b.CompilerVersion, a.SourcePolicy, runtimeID, "single-source-package-main-v1", a.Guarantees, b.Toolchain, m.ABIVersion, m.Version})
	return Digest(append([]byte("vm/compiler/v1\x00"), compilerRules...)), runtimeID
}
