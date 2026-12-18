FROM golang:1.26.12-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff AS builder-backend

WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod verify && \
    go install github.com/swaggo/swag/cmd/swag@v1.16.6 && \
    go generate ./backend

# This development-only source build intentionally receives no .git directory
# through .dockerignore. Published images consume the separately verified
# candidate binary, whose exact revision and clean-tree state are recorded.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 GOOS=linux go build -trimpath -buildvcs=false \
    -ldflags "-s -w" -o /out/kessoku-api ./cmd
RUN --mount=type=cache,target=/go/pkg/mod CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -o /out/combined-init ./cmd/combined-init

FROM node:24.15.0-bookworm@sha256:f22d6a1f082c02f292e86929b5b0442ac2e5eaf438a5dea9b1566601c3e05940 AS builder-admin-frontend

WORKDIR /src/frontend/admin-web
COPY frontend/admin-web/package.json frontend/admin-web/package-lock.json frontend/admin-web/.npmrc ./
RUN --mount=type=cache,target=/root/.npm \
    test "$(npm --version)" = "11.12.1" && \
    npm ci

# The reviewed UI source is part of the same Kessoku commit. No repository,
# branch, URL, or alternate path can be supplied as a build argument.
COPY frontend/admin-web/ ./
COPY backend/service/starryControl.go /src/backend/service/starryControl.go
COPY examples/managed-relay/ /src/examples/managed-relay/
COPY .github/workflows/build.yml /src/.github/workflows/build.yml
# Admin source-policy tests verify the cross-origin WebClient contract as one
# reviewed monorepo surface. Keep the required peer sources visible in this
# isolated build stage without installing or executing a second dependency tree.
COPY frontend/web-client/src/ /src/frontend/web-client/src/
RUN --mount=type=cache,target=/root/.npm \
    npm audit --omit=dev --audit-level=high && \
    npm audit signatures && \
    npm run lint && \
    npm test && \
    npm run build && \
    find dist -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum > /tmp/admin-1.sha256 && \
    npm run build && \
    find dist -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum > /tmp/admin-2.sha256 && \
    diff -u /tmp/admin-1.sha256 /tmp/admin-2.sha256 && \
    mkdir -p /out && \
    cp /tmp/admin-2.sha256 /out/ADMIN-WEB-DIST-SHA256SUMS && \
    npm sbom --omit=dev --sbom-format cyclonedx > /out/kessoku-admin-web.cdx.json && \
    node -e 'const fs=require("fs");const s=JSON.parse(fs.readFileSync("/out/kessoku-admin-web.cdx.json"));if(s.components.some(c=>!(c.licenses||[]).length))throw new Error("missing production licence metadata")'

FROM node:24.15.0-bookworm@sha256:f22d6a1f082c02f292e86929b5b0442ac2e5eaf438a5dea9b1566601c3e05940 AS builder-web-client

WORKDIR /src/frontend/web-client
COPY frontend/web-client/package.json frontend/web-client/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    test "$(node --version)" = "v24.15.0" && \
    test "$(npm --version)" = "11.12.1" && \
    npm ci
COPY frontend/web-client/ ./
RUN --mount=type=cache,target=/root/.npm \
    npm audit --omit=dev --audit-level=high && \
    npm audit signatures && \
    npm run lint && \
    npm test && \
    npm run build && \
    find dist -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum > /tmp/client-1.sha256 && \
    npm run build && \
    find dist -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum > /tmp/client-2.sha256 && \
    diff -u /tmp/client-1.sha256 /tmp/client-2.sha256 && \
    mkdir -p /out && \
    cp /tmp/client-2.sha256 /out/WEB-CLIENT-DIST-SHA256SUMS && \
    npm sbom --sbom-format cyclonedx > /out/kessoku-web-client.cdx.json && \
    node -e 'const fs=require("fs");const s=JSON.parse(fs.readFileSync("/out/kessoku-web-client.cdx.json"));if(s.components.some(c=>!(c.licenses||[]).length))throw new Error("missing licence metadata");if(!s.components.some(c=>c.name==="@bufbuild/protobuf"&&c.version==="2.9.0"&&(c.licenses||[]).length))throw new Error("web client runtime dependency missing from SBOM")'

FROM debian:bookworm-slim@sha256:abd67ffcfa541b485a3dff59865ab629aa048a6c613e639d36e7456b0b229241

WORKDIR /app
COPY --from=builder-backend /out/kessoku-api /app/kessoku-api
COPY --from=builder-backend /out/combined-init /app/combined-init
COPY --from=builder-backend /src/conf /app/conf/
COPY --from=builder-backend /src/resources/i18n /app/resources/i18n/
COPY --from=builder-backend /src/resources/public /app/resources/public/
COPY --from=builder-backend /src/resources/templates /app/resources/templates/
COPY --from=builder-backend /src/resources/version /app/resources/version
COPY --from=builder-backend /src/docs /app/docs/
COPY --from=builder-backend /src/LICENSE /app/LICENSE
COPY --from=builder-admin-frontend /src/frontend/admin-web/dist/ /app/resources/admin/
COPY --from=builder-admin-frontend /src/frontend/admin-web/LICENSE /app/ADMIN-WEB-LICENSE
COPY --from=builder-admin-frontend /out/ /app/sbom/
COPY --from=builder-web-client /src/frontend/web-client/dist/ /app/resources/client/
COPY --from=builder-web-client /out/ /app/sbom/
COPY --from=builder-web-client /src/frontend/web-client/LICENSE /app/WEB-CLIENT-LICENSE
COPY --from=builder-web-client /src/frontend/web-client/NOTICE.md /app/WEB-CLIENT-NOTICE.md

RUN test ! -e /app/resources/web && \
    test ! -e /app/resources/web2 && \
    test -s /app/resources/admin/index.html && \
    test -s /app/resources/client/index.html && \
    test -s /app/resources/client/third-party-licenses/@bufbuild-protobuf-2.9.0.txt && \
    mkdir -p /app/data /app/runtime && \
    chown -R 65534:65534 /app/data /app/runtime

USER 65534:65534
VOLUME /app/data
EXPOSE 21114 21121 21122
CMD ["./kessoku-api"]
