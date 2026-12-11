package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"

	"drop-platform/services/drop-service/internal/service"
)

const claimedTopic = "drop.claimed"

var (
	_ Publisher              = (*KafkaPublisher)(nil)
	_ Publisher              = NoopPublisher{}
	_ service.EventPublisher = (*KafkaPublisher)(nil)
	_ service.EventPublisher = NoopPublisher{}
)

type Publisher interface {
	service.EventPublisher
	Close() error
}

type KafkaPublisher struct {
	writer *kafka.Writer
}

func NewKafkaPublisher(brokers []string) *KafkaPublisher {
	return &KafkaPublisher{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			Topic:        claimedTopic,
			Balancer:     &kafka.LeastBytes{},
			BatchTimeout: 10 * time.Millisecond,
		},
	}
}

func (p *KafkaPublisher) PublishClaimed(ctx context.Context, event service.ClaimEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal claim event: %w", err)
	}

	message := kafka.Message{
		Key:   []byte(strconv.FormatInt(event.DropID, 10)),
		Value: payload,
		Time:  event.ClaimedAt,
	}
	if err := p.writer.WriteMessages(ctx, message); err != nil {
		return fmt.Errorf("publish claim event: %w", err)
	}

	return nil
}

func (p *KafkaPublisher) Close() error {
	return p.writer.Close()
}

type NoopPublisher struct{}

func (NoopPublisher) PublishClaimed(context.Context, service.ClaimEvent) error {
	return nil
}

func (NoopPublisher) Close() error {
	return nil
}

func NewPublisherFromEnv() Publisher {
	brokers := parseBrokers(os.Getenv("KAFKA_BROKERS"))
	if len(brokers) == 0 {
		return NoopPublisher{}
	}

	return NewKafkaPublisher(brokers)
}

func parseBrokers(raw string) []string {
	brokers := make([]string, 0)
	for _, broker := range strings.Split(raw, ",") {
		if broker = strings.TrimSpace(broker); broker != "" {
			brokers = append(brokers, broker)
		}
	}

	return brokers
}
