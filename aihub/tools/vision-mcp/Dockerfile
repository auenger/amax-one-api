# Multi-stage: build in golang, run in golang (which ships its own CA certs,
# so no apk network access needed for ca-certificates).
# Pass --build-arg GOPROXY=... if your environment blocks the default proxy.
FROM golang:1.22 AS builder
ARG GOPROXY
ARG GOSUMDB
ENV GOPROXY=${GOPROXY:-https://proxy.golang.org,direct}
ENV GOSUMDB=${GOSUMDB:-sum.golang.org}
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /vision-mcp .

FROM golang:1.22
COPY --from=builder /vision-mcp /vision-mcp
EXPOSE 8088
ENTRYPOINT ["/vision-mcp", "-c", "/config.yaml"]
