# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG GOFLAGS
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/cluster ./examples/cluster

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache ca-certificates wget
WORKDIR /app

COPY --from=builder /out/cluster /app/cluster
COPY examples/cluster/seed/web /app/web

ENTRYPOINT ["/app/cluster"]
