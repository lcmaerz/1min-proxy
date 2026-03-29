FROM golang:1.22-alpine AS builder

WORKDIR /src
ARG VERSION=dev

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/1min-proxy ./cmd/proxy

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/1min-proxy /1min-proxy
EXPOSE 8080
ENTRYPOINT ["/1min-proxy"]
