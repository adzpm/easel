# Run it locally

You need Go 1.27 and Node 26 or newer.

```sh
cd web
npm ci
npm run wasm     # build the Go core and the Markdown renderer to web/public/core/*.<hash>.wasm.gz
npm run dev      # http://localhost:5173
```

Tests and checks:

```sh
go test ./...                    # core, codegen, the invariant
PARFAIT_SHARD=2/4 go test ./core   # the second of four parts of the core's tests, as CI runs them
golangci-lint run ./...
cd web
npm run check && npm run lint && npm test
npm run build && npm run test:e2e   # browser tests, headless Chromium
npm run perf                        # the editor on designs of 5000 to 19500 blocks
npm run size                        # the size budgets of both wasm binaries
```

CI runs the core's tests with the race detector in four parts side by side: each test belongs to one part by a hash of its name, and the heavy tests (`splitTests` in `core/shard_test.go`) give each of their cases to one part and skip the others' as "runs in another shard"; a large document's sessions are split between a few cases. A last job (`cmd/shardcheck`) reads every part's `go test -json` output and fails unless every test `go test -list` lists ran in exactly one part and every case in exactly one, so a test the split does not see fails CI. Everything else in Go (vet, lint, the other packages with the race detector, the fuzzing) is one job; a change of documentation alone (Markdown at the top of the repository, `docs/`) runs none of them.

The site's container image (`docker/Dockerfile`) is the built site served by `cmd/parfait-web`, a small Go file server: the site on port 8080, and on 8081 only `/healthz`, for liveness probes, outside the site's cap on connections. Only files whose names carry a hash of their content are cached for good: those Vite's manifest (`dist/.vite/manifest.json`) lists under their hashed names, and the core's files, whose names hold the start of their SHA-256; `parfait-web hashed -root web/dist` lists them, and the image build and the server's start fail if the build says a file is hashed that is not. For every change to the code, CI builds the two-platform image archive the release builds, loads its linux/amd64 image and runs it read-only (`docker/load.sh`, `docker/run-check.sh`): the status, type, cache rule and headers of every file (`docker/check.sh`), the file modes, the smoke test (`web/smoke/`) and SIGTERM; then it scans the archive per platform (`docker/scan.sh`) and pushes it to a registry on the runner (`docker/push.sh`). A tag `vX.Y.Z` on a commit of `main` runs the release workflow: every CI job on that commit (none may be skipped), the archive built once and scanned, then, in the push job, that archive run and checked the same way and pushed as it is to `registry.adz.pm/adzpm/parfait:X.Y.Z`, the only tag. The Smoke workflow, started by hand, runs the smoke test against the published site; locally, `SMOKE_URL=https://parfait.adz.pm/ npx playwright test -c playwright.smoke.config.ts` in `web/` does the same.

The command-line tool renders and exports without the browser:

```sh
go run ./cmd/parfait render -size 100x30 core/testdata/samples/mail.json
go run ./cmd/parfait export -o /tmp/mail core/testdata/samples/mail.json
```
