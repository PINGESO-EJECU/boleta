# syntax=docker/dockerfile:1.7
# Etapa 1: Build de Vite
FROM --platform=$BUILDPLATFORM node:22.22.0-alpine3.23@sha256:e4bf2a82ad0a4037d28035ae71529873c069b13eb0455466ae0bc13363826e34 AS web-build
WORKDIR /repo

RUN corepack enable && corepack prepare pnpm@10.13.1 --activate

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json ./apps/web/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile --ignore-scripts --filter @pingeso-ejecu/boleta-web

COPY apps/web/ ./apps/web/
RUN pnpm --filter @pingeso-ejecu/boleta-web build

# Etapa 2: Build del spa-server en Go
FROM --platform=$BUILDPLATFORM golang:1.26.5-alpine3.23@sha256:622e56dbc11a8cfe87cafa2331e9a201877271cbff918af53d3be315f3da88cc AS server-build
WORKDIR /src
COPY apps/web/spa-server/main.go ./
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/spa-server ./main.go

# Etapa 3: Runtime Distroless (0 CVEs de sistema operativo, usuario nonroot)
FROM gcr.io/distroless/static-debian13:nonroot@sha256:f7f8f729987ad0fdf6b05eeeae94b26e6a0f613bdf46feea7fc40f7bd72953e6
WORKDIR /app
COPY --from=server-build --chown=nonroot:nonroot /out/spa-server /app/spa-server
COPY --from=web-build --chown=nonroot:nonroot /repo/apps/web/dist /srv
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/spa-server"]