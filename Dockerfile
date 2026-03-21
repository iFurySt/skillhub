FROM golang:1.26.1-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/skillhub ./cmd/skillhub
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/skillhub-cli ./cmd/skillhub-cli

FROM alpine:3.21

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /out/skillhub /usr/local/bin/skillhub
COPY --from=builder /out/skillhub-cli /usr/local/bin/skillhub-cli
COPY --from=builder /src/.env.example /app/.env.example

EXPOSE 8080

CMD ["skillhub"]
