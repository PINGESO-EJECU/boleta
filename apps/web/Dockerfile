# syntax=docker/dockerfile:1.7
# Etapa 1: Construcción (Build)
FROM node:22.22.0-alpine3.23@sha256:e4bf2a82ad0a4037d28035ae71529873c069b13eb0455466ae0bc13363826e34 AS build-stage
WORKDIR /repo

RUN corepack enable && corepack prepare pnpm@10.13.1 --activate

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json ./apps/web/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile --ignore-scripts --filter @pingeso-ejecu/boleta-web

COPY apps/web/ ./apps/web/
RUN pnpm --filter @pingeso-ejecu/boleta-web build

# Etapa 2: Producción (Nginx)
FROM nginxinc/nginx-unprivileged:alpine AS production-stage
USER 0:0
RUN apk update && apk upgrade --no-cache
COPY --from=build-stage /repo/apps/web/dist /usr/share/nginx/html
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
USER 101:101
EXPOSE 8080
CMD ["nginx", "-g", "daemon off;"]