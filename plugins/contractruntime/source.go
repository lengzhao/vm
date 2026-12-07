package contractruntime

import (
	"embed"

	"github.com/lengzhao/vm/cap/protocol"
)

//go:embed context.go gas.go object.go call.go control.go sdk.go.tmpl
var sources embed.FS

// SDKSource is the single source for both the generated SDK and standalone builds.
func SDKSource() []byte {
	data, err := sources.ReadFile("sdk.go.tmpl")
	if err != nil {
		panic(err)
	}
	return data
}

// SourceFiles includes all trusted runtime, protocol and SDK code used by builds.
// The returned map is independent so callers cannot mutate subsequent bundles.
func SourceFiles() map[string]string {
	files := protocol.SourceFiles()
	for _, name := range []string{"context.go", "gas.go", "object.go", "call.go", "control.go"} {
		data, err := sources.ReadFile(name)
		if err != nil {
			panic(err)
		}
		files["plugins/contractruntime/"+name] = string(data)
	}
	files["contractapi/api.go"] = string(SDKSource())
	return files
}
