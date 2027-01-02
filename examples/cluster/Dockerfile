# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG GOFLAGS
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/cluster ./examples/cluster

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget
WORKDIR /app

COPY --from=builder /out/cluster /app/cluster
COPY examples/cluster/seed/web /app/web

ENTRYPOINT ["/app/cluster"]
