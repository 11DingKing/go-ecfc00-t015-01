# syntax=docker/dockerfile:1

# Build stage: compile a static binary for the target architecture.
FROM --platform=$BUILDPLATFORM golang:1.26 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/forestpatrol ./cmd/server

# Runtime stage: minimal image containing only the compiled service.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/forestpatrol /forestpatrol
EXPOSE 50375
ENTRYPOINT ["/forestpatrol"]
