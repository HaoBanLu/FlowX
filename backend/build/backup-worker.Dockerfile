FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/backup-worker ./cmd/backup-worker

FROM postgres:18-alpine
COPY --from=builder /out/backup-worker /usr/local/bin/backup-worker
USER postgres
ENTRYPOINT ["backup-worker"]
