package builder

import (
	"fmt"

	"github.com/lengzhao/pluginkit"

	capbuilder "github.com/lengzhao/vm/cap/builder"
	sandbox "github.com/lengzhao/vm/plugins/sandbox/docker"
)

type Config struct {
	GoBinary  string          `json:"goBinary"`
	GoVersion string          `json:"goVersion"`
	Sandbox   *sandbox.Config `json:"sandbox"`
}

func New(c Config) (capbuilder.Builder, error) {
	if c.Sandbox != nil {
		return nil, fmt.Errorf("sandbox configuration requires builder/docker")
	}
	return newBackend(c)
}
func newBackend(c Config) (capbuilder.Builder, error) {
	var d *sandbox.Docker
	if c.Sandbox != nil {
		sc := *c.Sandbox
		if sc.MemoryMB == 0 {
			sc.MemoryMB = 1024
		}
		if sc.TmpMB == 0 {
			sc.TmpMB = 512
		}
		if sc.PIDs == 0 {
			sc.PIDs = 256
		}
		var err error
		d, err = sandbox.New(sc)
		if err != nil {
			return nil, err
		}
	}
	return NewBackend(Options{GoBinary: c.GoBinary, GoVersion: c.GoVersion, Sandbox: d}), nil
}
func init() {
	pluginkit.Register("builder/local", New)
	pluginkit.Register("builder/docker", NewDocker)
}
func NewDocker(c Config) (capbuilder.Builder, error) {
	if c.Sandbox == nil {
		return nil, fmt.Errorf("sandbox required for Docker builder")
	}
	return newBackend(c)
}
