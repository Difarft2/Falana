# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine3.25 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/fala-core ./cmd/server

FROM alpine:3.25.1

RUN apk add --no-cache ca-certificates \
    && addgroup -S appgroup \
    && adduser -S -G appgroup -H -s /sbin/nologin appuser

WORKDIR /app
COPY --from=builder /out/fala-core /app/fala-core

USER appuser
EXPOSE 8081

ENTRYPOINT ["/app/fala-core"]
