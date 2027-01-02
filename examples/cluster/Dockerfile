# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

FROM golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG GOFLAGS
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/cluster ./examples/cluster

FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
RUN apk add --no-cache ca-certificates wget
WORKDIR /app

COPY --from=builder /out/cluster /app/cluster
COPY examples/cluster/seed/web /app/web

ENTRYPOINT ["/app/cluster"]
