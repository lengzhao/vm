# WASI reproducibility

Use the built-in local Go builder with the deterministic Go frontend and
wasip1/wasm. The verified Go 1.27.3 release set covers Darwin/arm64 and
Linux/arm64. Use trusted immutable Go installations and trusted caches.
The release check covers go, asm, compile and link, not the entire GOROOT.
The configured launcher discovers the installation. Builds use its actual
bin/go offline, with read-only module resolution and embedded dependencies.
For go-wasi-offline-v2 the toolchain binary_sha256 identifies the approved
binary set across hosts. Other releases and hosts retain distinct tool hashes.
Native, TinyGo and the separate sandbox recipe are outside this comparison.

Read compiler_profile_id and runtime_profile_id from the validated manifest.
Check both against the intended protocol configuration. A profile is independent
of contract bytes. SourceSHA256 covers the input to Compile, so a caller linking
source first must separately retain the original digest. Gas and runtime changes
affect both profiles. Bump pipeline and host semantic versions when changing
their rules. cap/compiler.Classify returns an empty code on success. Only
SOURCE_SYNTAX, SOURCE_TYPE and SOURCE_POLICY are source diagnostics. Unknown
errors, build exits, timeouts and missing tools are local failures. The VM does
not settle publication or decide the chain's compilation window.

From a clean checkout with modules cached, run on Darwin/arm64 with Go 1.27.3

```sh
go test ./...
go vet ./...
go test ./plugins/compiler -run TestV04 -count=1 -v > /tmp/v04-darwin.log
deps=$(mktemp -d)
go mod vendor -o "$deps"
mkdir -p vendor
docker run --rm --network none -v "$PWD:/src:ro" -v "$deps:/src/vendor:ro" -w /src golang@sha256:e519d3b0a5b285e5aa53ab9eef02bc6bbb9cb04608389b743a136a9ce75f0d1e go test ./plugins/compiler -run TestV04 -count=1 -v > /tmp/v04-linux.log
rmdir vendor
for host in darwin linux; do
  sed -n 's/.*VECTOR //p' /tmp/v04-$host.log > /tmp/v04-$host.rows
  test "$(wc -l < /tmp/v04-$host.rows)" -eq 9 || exit 1
done
diff -u /tmp/v04-darwin.rows /tmp/v04-linux.rows
```

Columns are sample, round, Manifest, ABI, Gas, Wasm, compiler profile, runtime
profile. Each round has its own output and empty Go cache. Round 2 uses a shell
launcher. The Linux container is an independent OS environment on the same Mac.
