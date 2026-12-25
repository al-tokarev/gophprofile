package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("gophprofile-broker")

// RabbitMQ — обёртка над подключением и каналом
type RabbitMQ struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewRabbitMQ подключается к RabbitMQ и объявляет exchange/очереди.
func NewRabbitMQ(url string) (*RabbitMQ, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	if err := ch.ExchangeDeclare(
		"avatars.exchange",
		"direct",
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare exchange: %w", err)
	}

	if _, err := ch.QueueDeclare("avatar.uploaded", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("declare upload queue: %w", err)
	}
	if err := ch.QueueBind("avatar.uploaded", "avatar.uploaded", "avatars.exchange", false, nil); err != nil {
		return nil, fmt.Errorf("bind upload queue: %w", err)
	}

	if _, err := ch.QueueDeclare("avatar.delete", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("declare delete queue: %w", err)
	}
	if err := ch.QueueBind("avatar.delete", "avatar.delete", "avatars.exchange", false, nil); err != nil {
		return nil, fmt.Errorf("bind delete queue: %w", err)
	}

	return &RabbitMQ{conn: conn, ch: ch}, nil
}

// Publish отправляет событие в exchange.
func (r *RabbitMQ) Publish(ctx context.Context, routingKey string, event any) error {
	ctx, span := tracer.Start(ctx, "rabbitmq.publish",
		trace.WithAttributes(
			attribute.String("messaging.system", "rabbitmq"),
			attribute.String("messaging.destination", routingKey),
		),
	)
	defer span.End()

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	headers := amqp.Table{}
	for k, v := range carrier {
		headers[k] = v
	}

	err = r.ch.PublishWithContext(ctx,
		"avatars.exchange", routingKey, false, false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
			Body:         body,
			Headers:      headers,
		},
	)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("publish: %w", err)
	}
	return nil
}

// Consume запускает цикл чтения очереди с ручным ack.
// Поведение по результату handler:
//   - nil → ack (сообщение обработано);
//   - ErrInvalidMessage → nack без requeue (постоянная ошибка);
//   - любая другая err → nack с requeue (временная ошибка: сеть, БД, S3 —
//     сообщение вернётся в очередь для повторной попытки).
func (r *RabbitMQ) Consume(ctx context.Context, queue string, handler func(context.Context, []byte) error) error {
	ch, err := r.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel for %s: %w", queue, err)
	}
	defer ch.Close()

	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", queue, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-msgs:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("consume %s: channel closed unexpectedly", queue)
			}

			carrier := propagation.MapCarrier{}
			for k, v := range msg.Headers {
				if s, ok := v.(string); ok {
					carrier[k] = s
				}
			}
			msgCtx := otel.GetTextMapPropagator().Extract(ctx, carrier)

			msgCtx, span := tracer.Start(msgCtx, "rabbitmq.consume",
				trace.WithAttributes(
					attribute.String("messaging.system", "rabbitmq"),
					attribute.String("messaging.destination", queue),
				),
			)

			err := handler(msgCtx, msg.Body)
			span.End()

			if err != nil {
				slog.Error("handle message failed", "queue", queue, "error", err)
				if errors.Is(err, ErrPermanent) {
					_ = msg.Nack(false, false)
					continue
				}
				_ = msg.Nack(false, true)
				continue
			}
			_ = msg.Ack(false)
		}
	}
}

// Close закрывает канал и соединение.
func (r *RabbitMQ) Close() {
	_ = r.ch.Close()
	_ = r.conn.Close()
}

func (r *RabbitMQ) QueueLength(queue string) (int, error) {
	ch, err := r.conn.Channel()
	if err != nil {
		return 0, err
	}
	defer ch.Close()

	q, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil)
	if err != nil {
		return 0, err
	}
	return q.Messages, nil
}

func (r *RabbitMQ) Ping(ctx context.Context) error {
	if r.ch.IsClosed() {
		return fmt.Errorf("channel closed")
	}

	ch, err := r.conn.Channel()
	if err != nil {
		return err
	}
	return ch.Close()
}
