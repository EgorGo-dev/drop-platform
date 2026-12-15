FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /drop-service ./services/drop-service/cmd

FROM alpine:3.21

RUN apk --no-cache add ca-certificates tzdata wget

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

COPY --from=builder /drop-service /usr/local/bin/drop-service

USER appuser

EXPOSE 50052

ENTRYPOINT ["drop-service"]