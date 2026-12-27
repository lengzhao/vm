package assembly

import (
	"time"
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

// PolicyPlugins returns fresh policy nodes for a single graph.
func PolicyPlugins(c Options) map[string]any {
	return map[string]any{
		"security": node("security/go", nil, nil),
		"policy":   node("policy/go", map[string]any{"enableSecurity": c.EnableSecurityChecks, "deterministic": c.RequireDeterminism}, map[string]any{"reviewer": "security"}),
	}
}

// CompilerConfig constructs only the source-to-artifact pipeline.
func CompilerConfig(c Options) Config {
	c = defaults(c)
	p := PolicyPlugins(c)
	addCompiler(p, c)
	return Config{Root: "compiler", Plugins: p}
}

// ExecutionConfig constructs a stateful executor without a build toolchain.
func ExecutionConfig(c Options) Config {
	c = defaults(c)
	p := PolicyPlugins(c)
	addExecution(p, c)
	return Config{Root: "executor", Plugins: p}
}

func DefaultConfig(c Options) Config {
	c = defaults(c)
	p := PolicyPlugins(c)
	addCompiler(p, c)
	addExecution(p, c)
	p["deployer"] = node("deployment/default", nil, map[string]any{"store": "contracts", "validator": "validator"})
	p["query"] = node("query/default", nil, map[string]any{"policy": "policy", "abi": "abi", "contracts": "kernel", "validator": "validator", "estimator": "profiler", "simulator": "executor"})
	p["vm"] = node("app/default", nil, map[string]any{"compiler": "compiler", "deployer": "deployer", "contracts": "kernel", "executor": "executor", "kernel": "kernel", "abi": "query", "estimation": "query", "simulation": "executor"})
	return Config{Root: "vm", Plugins: p}
}

func addCompiler(p map[string]any, c Options) {
	p["abi"] = node("abi/go", nil, nil)
	p["injector"] = node("gas/injector", nil, nil)
	p["profiler"] = node("gas/profiler", nil, nil)
	p["frontend"] = node("frontend/go", map[string]any{"requireDeterminism": c.RequireDeterminism}, map[string]any{"policy": "policy", "abi": "abi", "injector": "injector", "profiler": "profiler"})
	p["builder"] = node("builder/local", nil, nil)
	p["compiler"] = node("compiler/go", map[string]any{"outputDir": c.ContractStorageDir, "requireDeterminism": c.RequireDeterminism}, map[string]any{"frontend": "frontend", "builder": "builder"})
}

func addExecution(p map[string]any, c Options) {
	p["state"] = node("state/memory", nil, nil)
	p["validator"] = node("policy/artifact", map[string]any{"requireDeterminism": c.RequireDeterminism}, map[string]any{"policy": "policy"})
	p["binding"] = node("deployment/validator", nil, nil)
	p["meters"] = node("gas/meters", nil, nil)
	p["contracts"] = node("storage/filesystem", map[string]any{"directory": c.ContractStorageDir}, nil)
	p["runner"] = node("runner/process", map[string]any{"timeout": c.ExecutionTimeout.String()}, nil)
	p["kernel"] = node("execution/default", map[string]any{"maxCallDepth": c.MaxCallDepth, "maxGasLimit": c.MaxGasLimit, "enableGasMetering": c.EnableGasMetering, "executionTimeout": c.ExecutionTimeout.String()}, map[string]any{"contracts": "contracts", "runner": "runner", "meters": "meters", "validator": "validator", "binding": "binding"})
	p["executor"] = node("executor/default", map[string]any{"executionTimeout": c.ExecutionTimeout.String()}, map[string]any{"state": "state", "kernel": "kernel"})
}
