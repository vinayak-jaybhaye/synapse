FROM golang:1.26-alpine AS builder
WORKDIR /workspace/apps/relay
COPY packages/safelog/ /workspace/packages/safelog/
COPY apps/relay/go.mod apps/relay/go.sum ./
RUN go mod download || true
COPY apps/relay/ .
RUN go build -o main ./cmd/server

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /workspace/apps/relay/main .
CMD ["./main"]
