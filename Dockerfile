ARG UID=986
ARG GID=978

FROM node:22-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund

FROM node:22-alpine AS runtime
ARG UID
ARG GID
RUN addgroup -g "$GID" mcp && adduser -u "$UID" -G mcp -D mcp
WORKDIR /app
COPY --from=deps --chown=$UID:$GID /app/node_modules ./node_modules
COPY --chown=$UID:$GID package.json ./
COPY --chown=$UID:$GID src/ ./src/

USER mcp

ENV NODE_ENV=production \
    PORT=8080

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health >/dev/null 2>&1 || exit 1

CMD ["node", "src/index.js"]
