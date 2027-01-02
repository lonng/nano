# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG GOFLAGS
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/e2e-server ./tests/e2e/app

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
WORKDIR /app

COPY --from=builder /out/e2e-server /app/e2e-server

ENTRYPOINT ["/app/e2e-server"]
