# ---- Stage 1: Build frontend ----
FROM node:22-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# ---- Stage 2: Build backend ----
FROM golang:1.25-alpine AS backend-builder
WORKDIR /app
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o healthops ./cmd/healthops

# ---- Stage 3: Runtime ----
FROM alpine:3.24
RUN apk --no-cache add ca-certificates tzdata procps bind-tools openssh-client su-exec
WORKDIR /app

# Create non-root user
RUN addgroup -g 1000 app && adduser -D -u 1000 -G app app

# Copy backend binary, config, and runtime entrypoint
COPY --from=backend-builder /app/healthops .
COPY --from=backend-builder /app/config ./config/
COPY docker/healthops-entrypoint.sh /usr/local/bin/healthops-entrypoint.sh

# Copy frontend dist
COPY --from=frontend-builder /app/frontend/dist ./frontend/dist/

# Create data directory with correct ownership
RUN mkdir -p data && chmod +x /usr/local/bin/healthops-entrypoint.sh && chown -R app:app /app

ENV CONFIG_PATH=/app/config/default.json
ENV DATA_DIR=/app/data
ENV FRONTEND_DIR=/app/frontend/dist

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/healthops-entrypoint.sh"]
