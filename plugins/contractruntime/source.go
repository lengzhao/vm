package contractruntime

import (
	"embed"
	binary "github.com/lengzhao/binary"

	"github.com/lengzhao/vm/cap/protocol"
)

//go:embed context.go gas.go object.go call.go control.go codec.go codec_error.go sdk.go.tmpl
var sources embed.FS

// BinaryModuleVersion pins the dependency in hermetic standalone builds as well
// as the host module. The generated module is included in RuntimeDigest.
const BinaryModuleVersion = "v0.4.0"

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
	files["go.mod"] = "module github.com/lengzhao/vm\n\ngo 1.26.1\n\nrequire github.com/lengzhao/binary " + BinaryModuleVersion + "\nreplace github.com/lengzhao/binary => ./deps/binary\n"
	for n, s := range binary.SourceFiles() {
		files["deps/binary/"+n] = s
	}
	for _, name := range []string{"context.go", "gas.go", "object.go", "call.go", "control.go", "codec.go", "codec_error.go"} {
		data, err := sources.ReadFile(name)
		if err != nil {
			panic(err)
		}
		files["plugins/contractruntime/"+name] = string(data)
	}
	files["contractapi/api.go"] = string(SDKSource())
	return files
}
