FROM golang:1.26-alpine AS builder
WORKDIR /workspace/apps/api
COPY packages/permissions/ /workspace/packages/permissions/
COPY packages/httpauth/ /workspace/packages/httpauth/
COPY packages/safelog/ /workspace/packages/safelog/
COPY packages/ratelimit/ /workspace/packages/ratelimit/
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download || true
COPY apps/api/ .
RUN go build -o main ./cmd/server

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /workspace/apps/api/main .
CMD ["./main"]
