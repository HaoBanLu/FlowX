FROM golang:1.26-alpine
RUN go install github.com/air-verse/air@v1.63.0
WORKDIR /workspace/backend
CMD ["air", "-c", ".air.toml"]
