# Binary Codec Implementation Plan

> **For agentic workers:** Use executing-plans in this session, test-first. Follow-up authorization: binary v0.4.0 published upstream; VM codec and TinyGo changes authorized for local commit. No VM push requested.

**Goal:** Strict bounded binary codec, shared by typed object access and cross-contract calls.
**Architecture:** Extend lengzhao/binary with a strict resource-accounted API, preserve its payload encoding, and use its published module version directly in VM; standalone builds materialize the upstream source bundle temporarily. ABI and wire protocol share recursive type descriptions; callers and callees check them before execution.
**Tech Stack:** Go, lengzhao/binary, native Go builder, WASI/wazero.
**Spec:** docs/superpowers/specs/2026-12-08-deterministic-codec-design.md

## Global Constraints

- Fixed little endian; no binary tags, custom methods, pointer/map/interface/float/int business types.
- 64 KiB/value and total call args, 256 args, depth 32, 65536 value nodes, 4096 type nodes, 256 fields/struct, 16 KiB type descriptions, 1 MiB logical allocation.
- Charge before work/allocation; errors latch and roll back the call tree.
- No compatibility dispatch; bump protocol/ABI/runtime/Gas/compiler identities.
- Design documents belong to this task; obsolete source snapshot spike patches were removed when switching to the published dependency.

## Review Focus

- Tiny hostile length headers cannot cause large allocations.
- Custom methods hidden in nested types cannot execute.
- Signed/unsigned and structurally different returns fail before child state changes.
- Ignored codec errors cannot commit writes.
- Native and WASI produce the same bytes and deterministic Gas.

### Task 1: Strict binary API

Files: github.com/lengzhao/binary v0.4.0 (published upstream), root go.mod/go.sum.
Interfaces: strict schema, limits/budget, NewCodec(charge) and Codec.Marshal/Unmarshal/Schema/Validate; shared reflection schema and wire validation.
- [x] Add failing short-read/canonical/limits/type-method tests and run them.
- [x] Implement strict prevalidation and bounded library codec paths; retain existing payload encoding.
- [x] Run upstream all/race/vet; preserve the upstream license and released module provenance.

### Task 2: VM SDK, ABI and protocol

Files: abi, cap/{protocol,runner,call}, plugins/{contractruntime,frontend/golang,hostprotocol,execution,compiler,artifact,policy,gas}, contractapi.
- [x] Add failing real-contract int64/struct CallAs and GetAs/SetAs tests.
- [x] Bundle fixed library sources and expose generic SDK helpers with gas/error latching.
- [x] Add go/types ABI type extraction, binary entry generation, typed argument/return metadata and host validation.
- [x] Bump identities; migrate examples and existing assertions to the final binary API.

### Task 3: End-to-end and regression verification

Files: assembly/regression tests, docs and examples.
- [x] Verify native/WASI calls, typed objects across transactions, wrong-type rejection, malicious data, ignored-error rollback, Gas and persistent recovery.
- [x] Run sequentially go test -p 1 -timeout 5m ./..., race equivalent, go vet ./..., git diff --check.
- [x] Independent review and fix actionable findings; report actual remaining limits.
