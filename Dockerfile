FROM golang:1.23-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/go-thingy .

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/go-thingy /usr/local/bin/go-thingy

ENTRYPOINT ["/usr/local/bin/go-thingy"]
