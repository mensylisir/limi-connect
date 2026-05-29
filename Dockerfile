FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git gcc musl-dev sqlite-dev

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -ldflags '-s -w' -o limictl ./cmd/limictl

FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata sqlite-libs

WORKDIR /app

COPY --from=builder /app/limictl /app/limictl
COPY configs/ /app/configs/
COPY scripts/ /app/scripts/

RUN mkdir -p /app/logs /app/workspaces

EXPOSE 8080

ENTRYPOINT ["/app/limictl"]
CMD ["-c", "/app/configs/config.yaml"]
