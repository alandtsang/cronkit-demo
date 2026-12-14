FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -o /out/demo ./cmd/demo
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 demo
COPY --from=builder /out/demo /usr/local/bin/demo
USER demo
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/demo"]
