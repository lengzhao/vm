package assembly

import (
	"time"

	"github.com/lengzhao/vm/cap/policy"
)

func defaults(c Options) Options {
	if c.ContractStorageDir == "" {
		c.ContractStorageDir = "./contracts"
	}
	if c.ExecutionTimeout <= 0 {
		c.ExecutionTimeout = 30 * time.Second
	}
	return c
}

func node(use string, config, deps map[string]any) any {
	n := map[string]any{"use": use}
	if config != nil {
		n["config"] = config
	}
	if deps != nil {
		n["deps"] = deps
	}
	return n
}

// CompilerConfig constructs only the source-to-artifact pipeline.
func CompilerConfig(c Options) Config {
	return preset(c, "compiler", addCompiler)
}

// ExecutionConfig constructs a stateful executor without a build toolchain.
func ExecutionConfig(c Options) Config {
	return preset(c, "executor", addExecution)
}

func DefaultConfig(c Options) Config {
	return preset(c, "vm", addCompiler, addExecution, addApp)
}

func preset(c Options, root string, parts ...func(map[string]any, Options)) Config {
	c = defaults(c)
	p := map[string]any{}
	for _, add := range parts {
		add(p, c)
	}
	return Config{Root: root, Plugins: p}
}

func addApp(p map[string]any, _ Options) {
	p["deployer"] = node("deployment/default", nil, map[string]any{"store": "contracts", "validator": "validator"})
	p["estimator"] = node("gas/estimator", nil, map[string]any{"contracts": "kernel", "estimator": "profiler", "simulator": "executor"})
	p["vm"] = node("app/default", nil, map[string]any{"compiler": "compiler", "deployer": "deployer", "contracts": "kernel", "executor": "executor", "abi": "frontend", "estimation": "estimator"})
}

func addCompiler(p map[string]any, c Options) {
	p["policy"] = node("policy/go", map[string]any{"enableSecurity": c.EnableSecurityChecks, "deterministic": c.RequireDeterminism, "intBits": c.Target.IntegerBits}, nil)
	p["profiler"] = node("gas/profiler", nil, nil)
	p["frontend"] = node("frontend/go", c.requirements(), map[string]any{"policy": "policy", "profiler": "profiler"})
	p["builder"] = node("builder/local", nil, nil)
	config := c.targetConfig()
	config["outputDir"] = c.ContractStorageDir
	p["compiler"] = node("compiler/go", config, map[string]any{"frontend": "frontend", "builder": "builder"})
}

func addExecution(p map[string]any, c Options) {
	p["state"] = node("state/memory", nil, nil)
	accept := c.targetConfig()
	accept["acceptedPolicies"] = []string{policy.SourceID(c.RequireDeterminism, c.Target.IntegerBits)}
	p["validator"] = node("policy/artifact", accept, nil)
	p["binding"] = node("deployment/validator", nil, nil)
	p["meters"] = node("gas/meters", nil, nil)
	p["contracts"] = node("storage/filesystem", map[string]any{"directory": c.ContractStorageDir}, nil)
	p["runner"] = node("runner/process", nil, nil)
	p["kernel"] = node("execution/default", map[string]any{"maxCallDepth": c.MaxCallDepth, "maxGasLimit": c.MaxGasLimit, "enableGasMetering": c.EnableGasMetering}, map[string]any{"contracts": "contracts", "runner": "runner", "meters": "meters", "validator": "validator", "binding": "binding"})
	p["executor"] = node("executor/default", map[string]any{"executionTimeout": c.ExecutionTimeout.String()}, map[string]any{"state": "state", "kernel": "kernel"})
}

// Return independent maps so customizing a node cannot mutate its siblings.
func (c Options) requirements() map[string]any {
	return map[string]any{"requireDeterminism": c.RequireDeterminism}
}

func (c Options) targetConfig() map[string]any {
	cfg := c.requirements()
	if c.Target.OS != "" {
		cfg["targetOS"] = c.Target.OS
	}
	if c.Target.Arch != "" {
		cfg["targetArch"] = c.Target.Arch
	}
	if c.Target.IntegerBits != 0 {
		cfg["intBits"] = c.Target.IntegerBits
	}
	return cfg
}
