// Package assembly delegates plugin graphs to PluginKit and manages the
// resulting instances. Import plugins/all or the desired individual plugins.
package assembly

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/lengzhao/pluginkit/config"
	yaml "gopkg.in/yaml.v3"
)

const MaxConfigBytes = 1 << 20

type Config struct {
	Root    string         `yaml:"root,omitempty" json:"root,omitempty"`
	Roots   []string       `yaml:"roots,omitempty" json:"roots,omitempty"`
	Plugins map[string]any `yaml:"plugins" json:"plugins"`
}

// Decode accepts one bounded YAML document and rejects unknown envelope fields.
func Decode(r io.Reader) (Config, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxConfigBytes+1))
	if err != nil {
		return Config{}, err
	}
	if len(data) > MaxConfigBytes {
		return Config{}, fmt.Errorf("configuration exceeds size limit")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Config{}, fmt.Errorf("expected a single configuration document")
	}
	return cfg, nil
}

// BuildServices binds named roots to the corresponding JSON fields of T.
// Additional nodes are bound to Dependencies []any with tag "dependencies".
// PluginKit resolves the entire graph in one pass, including shared instances.
func BuildServices[T any](ctx context.Context, cfg Config) (T, *Lifecycle, error) {
	var zero T
	if cfg.Root != "" {
		return zero, nil, fmt.Errorf("use a roots graph for typed services")
	}
	if len(cfg.Roots) == 0 {
		return BuildInto[T](ctx, cfg.Plugins)
	}
	roots := make(map[string]bool, len(cfg.Roots))
	for _, name := range cfg.Roots {
		if name == "" || name == "dependencies" || roots[name] || cfg.Plugins[name] == nil {
			return zero, nil, fmt.Errorf("invalid service root %q", name)
		}
		roots[name] = true
	}
	fields, err := config.Parse(cfg.Plugins)
	if err != nil {
		return zero, nil, err
	}
	bindings := map[string]any{}
	var deps []config.PluginUse
	for _, f := range fields {
		if roots[f.Name] {
			bindings[f.Name] = cfg.Plugins[f.Name]
		} else {
			deps = append(deps, f.Uses...)
		}
	}
	if len(deps) > 0 {
		bindings["dependencies"] = deps
	}
	return BuildInto[T](ctx, bindings)
}

func LoadInto[T any](ctx context.Context, r io.Reader) (T, *Lifecycle, error) {
	cfg, err := Decode(r)
	if err != nil {
		var zero T
		return zero, nil, err
	}
	return BuildServices[T](ctx, cfg)
}
