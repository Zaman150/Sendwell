# Railway build of the admin panel: the same image as admin/Dockerfile without
# the BuildKit secret mounts (source map uploads), which Railway's builder refuses.
# syntax=docker/dockerfile:1

# Stage 1: build the static admin panel once on the build platform.
FROM --platform=$BUILDPLATFORM node:22-alpine AS build
WORKDIR /app
# No TTY in a build: CI=true makes pnpm reinstall instead of prompting.
ENV CI=true
RUN corepack enable && corepack prepare pnpm@11.9.0 --activate
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
ARG VERSION=""
ARG COMMIT=""
RUN VITE_SENTRY_RELEASE="${VERSION:-$COMMIT}" pnpm build

# Stage 2: serve the built SPA from nginx; the entrypoint renders /config.js from env.
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY nginx-security-headers.conf /etc/nginx/warmbly-security-headers.conf
RUN nginx -t
COPY --from=build /app/dist /usr/share/nginx/html
# public/ files keep their checkout mode through the build; on a filesystem
# without POSIX permissions (exFAT/NTFS mounts) that is 0700 and nginx 403s.
RUN chmod -R a+rX /usr/share/nginx/html
COPY docker-entrypoint.sh /docker-entrypoint.d/40-warmbly-config.sh
RUN chmod +x /docker-entrypoint.d/40-warmbly-config.sh
EXPOSE 80
