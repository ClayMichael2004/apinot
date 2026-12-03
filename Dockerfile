# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=0.1.0
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/apipulse ./cmd/apipulse

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/apipulse /usr/local/bin/apipulse
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/apipulse"]
CMD ["check", "--no-dotenv"]
