package gateway

import "time"

type Options struct {
	RequestTimeout  time.Duration // таймаут одной попытки gRPC
	RetryAttempts   int
	RetryBaseDelay  time.Duration
	RetryMaxDelay   time.Duration
	CircuitFailures int
	CircuitCooldown time.Duration

	AdminToken   string
	AppName      string
	AppVersion   string
	MaxBodyBytes int64
}
