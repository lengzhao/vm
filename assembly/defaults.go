package assembly

import (
	"time"
)

func DefaultConfig(c Options) Config {
	if c.ContractStorageDir == "" {
		c.ContractStorageDir = "./contracts"
	}
	if c.ExecutionTimeout <= 0 {
		c.ExecutionTimeout = 30 * time.Second
	}
	node := func(use string, config, deps map[string]any) any {
		n := map[string]any{"use": use}
		if config != nil {
			n["config"] = config
		}
		if deps != nil {
			n["deps"] = deps
		}
		return n
	}
	return Config{Root: "vm", Plugins: map[string]any{
		"state":     node("state/memory", nil, nil),
		"security":  node("security/go", nil, nil),
		"abi":       node("abi/go", nil, nil),
		"policy":    node("policy/go", map[string]any{"enableSecurity": c.EnableSecurityChecks, "deterministic": c.RequireDeterminism}, map[string]any{"reviewer": "security"}),
		"validator": node("policy/artifact", map[string]any{"requireDeterminism": c.RequireDeterminism}, map[string]any{"policy": "policy"}),
		"binding":   node("deployment/validator", nil, nil),
		"deployer":  node("deployment/default", nil, map[string]any{"store": "contracts", "validator": "validator"}),
		"injector":  node("gas/injector", nil, nil), "profiler": node("gas/profiler", nil, nil), "meters": node("gas/meters", nil, nil),
		"frontend":  node("frontend/go", map[string]any{"requireDeterminism": c.RequireDeterminism}, map[string]any{"policy": "policy", "abi": "abi", "injector": "injector", "profiler": "profiler"}),
		"builder":   node("builder/local", nil, nil),
		"compiler":  node("compiler/go", map[string]any{"outputDir": c.ContractStorageDir, "requireDeterminism": c.RequireDeterminism}, map[string]any{"frontend": "frontend", "builder": "builder"}),
		"contracts": node("storage/filesystem", map[string]any{"directory": c.ContractStorageDir}, nil),
		"runner":    node("runner/process", map[string]any{"timeout": c.ExecutionTimeout.String()}, nil),
		"kernel":    node("execution/default", map[string]any{"maxCallDepth": c.MaxCallDepth, "maxGasLimit": c.MaxGasLimit, "enableGasMetering": c.EnableGasMetering, "executionTimeout": c.ExecutionTimeout.String()}, map[string]any{"contracts": "contracts", "runner": "runner", "meters": "meters", "validator": "validator", "binding": "binding"}),
		"executor":  node("executor/default", map[string]any{"executionTimeout": c.ExecutionTimeout.String()}, map[string]any{"state": "state", "kernel": "kernel"}),
		"query":     node("query/default", nil, map[string]any{"policy": "policy", "abi": "abi", "contracts": "kernel", "validator": "validator", "estimator": "profiler", "simulator": "executor"}),
		"vm":        node("app/default", nil, map[string]any{"compiler": "compiler", "deployer": "deployer", "contracts": "kernel", "executor": "executor", "kernel": "kernel", "abi": "query", "estimation": "query", "simulation": "executor"}),
	}}
}
