FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY backend/go.mod backend/go.sum* ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrator ./cmd/migrator

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/migrator /migrator
COPY backend/migrations /migrations
USER nonroot:nonroot
ENTRYPOINT ["/migrator"]
