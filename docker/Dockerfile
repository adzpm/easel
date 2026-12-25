# The site's image: the editor and the core built once, served by
# cmd/parfait-web on distroless. Every base is pinned by tag and digest (the
# multi-arch index of the tag), so a release is built on the bases its scan job
# scanned even if a tag moves in between; the digests are bumped with the
# dependency updates.

# The Go toolchain, for the core's WebAssembly build and for the server.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS go

# The site: the core and the Markdown renderer to WebAssembly, then the editor
# with Vite. Its output does not depend on the platform, so it is built once,
# on the build machine's.
FROM --platform=$BUILDPLATFORM node:26.15.1-alpine3.25@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS site
COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH \
    GOTOOLCHAIN=local
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY core core
COPY cmd/wasm cmd/wasm
COPY cmd/wasm-glamour cmd/wasm-glamour
COPY wasm wasm
COPY web web
# The commit, which the core reports as its version (there is no .git here
# for web/scripts/build-wasm.mjs to read it from); "dev" when it is not set.
ARG PARFAIT_VERSION
WORKDIR /src/web
RUN npm run wasm && npm run build

# The server: the standard library only, cross-compiled on the build machine,
# so no stage of the image runs under emulation.
FROM go AS server
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/parfait-web cmd/parfait-web
# The files the server will cache for good, those whose names carry a hash
# of their content: the build fails here if Vite's manifest or the core's
# names do not prove it (the server checks the same when it starts).
COPY --from=site /src/web/dist /site
RUN GOTOOLCHAIN=local go run ./cmd/parfait-web hashed -root /site
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOTOOLCHAIN=local \
    go build -trimpath -ldflags="-s -w" -o /out/parfait-web ./cmd/parfait-web

# The runtime: the static binary and the site, no shell, no package manager.
# The process writes nothing, so the root file system can be read-only.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

LABEL org.opencontainers.image.title="parfait" \
      org.opencontainers.image.description="parfait: design terminal UIs in the browser and export Bubble Tea and Lip Gloss Go code. The static site, served by a small Go file server" \
      org.opencontainers.image.source="https://github.com/adzpm/parfait"

# Read-only for everyone (directories searchable), whatever modes the build
# left: the server needs nothing more, and fails to start without a readable
# index.html.
COPY --from=server --chmod=0555 /out/parfait-web /usr/local/bin/parfait-web
COPY --from=site --chmod=a=rX /src/web/dist /app/web

# The site on 8080; on 8081 only /healthz, outside the site's connection cap,
# for liveness probes.
ENV LISTEN=:8080 \
    HEALTH_LISTEN=:8081 \
    WEB_DIR=/app/web
# the image's nonroot user
USER 65532:65532
EXPOSE 8080 8081

# Asks /healthz on HEALTH_LISTEN.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 CMD ["parfait-web", "healthcheck"]
ENTRYPOINT ["parfait-web"]
