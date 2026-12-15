# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
# Version the image reports. The default tracks the development baseline rather
# than a release, so a plain `docker build` never claims a tag it is not; pass
# --build-arg VERSION=<tag without the leading v> for a release image.
ARG VERSION=0.1.3-dev
# Empty builds the CLI only; BUILD_TAGS=webui embeds the offline Web UI.
ARG BUILD_TAGS=""
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -tags "${BUILD_TAGS}" \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/apinot ./cmd/apinot

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/apinot /usr/local/bin/apinot
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/apinot"]
CMD ["check", "--no-dotenv"]
