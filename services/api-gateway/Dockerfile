FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /api-gateway ./services/api-gateway/cmd

FROM alpine:3.21

RUN apk --no-cache add ca-certificates tzdata wget \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

COPY --from=builder /api-gateway /usr/local/bin/api-gateway

USER appuser

EXPOSE 50051 50052

ENTRYPOINT ["/usr/local/bin/api-gateway"]
