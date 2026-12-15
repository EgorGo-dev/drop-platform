FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY pkg/pb/user ./pkg/pb/user
COPY services/user-service ./services/user-service

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /user-service ./services/user-service/cmd

FROM alpine:3.21

RUN apk --no-cache add ca-certificates tzdata wget

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

COPY --from=builder /user-service /usr/local/bin/user-service

USER appuser

EXPOSE 50051

ENTRYPOINT ["user-service"]
