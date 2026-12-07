// Package runner registers the process execution backend.
package process

import (
	"fmt"
	"time"

	"github.com/lengzhao/pluginkit"

	caprunner "github.com/lengzhao/vm/cap/runner"
	sandbox "github.com/lengzhao/vm/plugins/sandbox/docker"
)

type Config struct {
	Timeout string `json:"timeout"`
}

func NewPlugin(c Config) (caprunner.Runner, error) {
	var timeout time.Duration
	var err error
	if c.Timeout != "" {
		timeout, err = time.ParseDuration(c.Timeout)
		if err != nil {
			return nil, err
		}
		if timeout <= 0 {
			return nil, fmt.Errorf("timeout must be positive")
		}
	}
	return New(timeout), nil
}
func init() { pluginkit.Register("runner/process", NewPlugin) }

// DockerConfig selects an isolated backend, with no fallback to host execution.
type DockerConfig struct {
	Timeout string         `json:"timeout"`
	Sandbox sandbox.Config `json:"sandbox"`
}

func NewDockerPlugin(c DockerConfig) (caprunner.Runner, error) {
	d, err := sandbox.New(c.Sandbox)
	if err != nil {
		return nil, err
	}
	timeout := 30 * time.Second
	if c.Timeout != "" {
		timeout, err = time.ParseDuration(c.Timeout)
		if err != nil {
			return nil, err
		}
		if timeout <= 0 {
			return nil, fmt.Errorf("timeout must be positive")
		}
	}
	return NewDocker(timeout, d), nil
}
func init() { pluginkit.Register("runner/docker", NewDockerPlugin) }
