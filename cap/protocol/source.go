package protocol

import "embed"

//go:embed protocol.go constants.go wire.go value.go
var sources embed.FS

// SourceFiles returns an independent copy for standalone contract builds.
func SourceFiles() map[string]string {
	files := map[string]string{}
	for _, name := range []string{"protocol.go", "constants.go", "wire.go", "value.go"} {
		data, err := sources.ReadFile(name)
		if err != nil {
			panic(err)
		}
		files["cap/protocol/"+name] = string(data)
	}
	return files
}
