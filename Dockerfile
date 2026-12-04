# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=0.1.2
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/apinot ./cmd/apinot

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/apinot /usr/local/bin/apinot
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/apinot"]
CMD ["check", "--no-dotenv"]
