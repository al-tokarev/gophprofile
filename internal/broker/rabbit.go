package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("gophprofile-broker")

// RabbitMQ — обёртка над подключением и каналом
type RabbitMQ struct {
	conn    *amqp.Connection
	ch      *amqp.Channel
	mu      sync.Mutex
	queueCh *amqp.Channel
	logger  *slog.Logger
}

// NewRabbitMQ подключается к RabbitMQ и объявляет exchange/очереди.
func NewRabbitMQ(url string, logger *slog.Logger) (*RabbitMQ, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	queueCh, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open queue channel: %w", err)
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
		_ = queueCh.Close()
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

	return &RabbitMQ{conn: conn, ch: ch, queueCh: queueCh, logger: logger}, nil
}

// Publish отправляет событие в exchange.
func (r *RabbitMQ) Publish(ctx context.Context, routingKey string, event any) error {
	ctx, span := tracer.Start(ctx, "rabbitmq.publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "rabbitmq"),
			attribute.String("messaging.destination", routingKey),
		),
	)
	defer span.End()

	body, err := json.Marshal(event)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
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
		span.SetStatus(codes.Error, err.Error())
		return fmt.Errorf("publish: %w", err)
	}
	return nil
}

// Consume запускает цикл чтения очереди с ручным ack.
// Поведение по результату handler:
//   - nil → ack (сообщение обработано);
//   - ErrPermanent → nack без requeue (постоянная ошибка);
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

			func() {
				msgCtx, span := tracer.Start(msgCtx, "rabbitmq.consume",
					trace.WithSpanKind(trace.SpanKindConsumer),
					trace.WithAttributes(
						attribute.String("messaging.system", "rabbitmq"),
						attribute.String("messaging.destination", queue),
					),
				)
				defer span.End()

				err := handler(msgCtx, msg.Body)
				if err != nil {
					span.RecordError(err)
					span.SetStatus(codes.Error, err.Error())

					r.logger.ErrorContext(ctx, "handle message failed", "queue", queue, "error", err)
					if errors.Is(err, ErrPermanent) {
						_ = msg.Nack(false, false)
					} else {
						_ = msg.Nack(false, true)
					}
					return
				}
				_ = msg.Ack(false)
			}()
		}
	}
}

// Close закрывает канал и соединение.
func (r *RabbitMQ) Close() {
	r.mu.Lock()
	if r.queueCh != nil {
		_ = r.queueCh.Close()
	}
	r.mu.Unlock()
	_ = r.ch.Close()
	_ = r.conn.Close()
}

func (r *RabbitMQ) QueueLength(queue string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.queueCh == nil || r.queueCh.IsClosed() {
		ch, err := r.conn.Channel()
		if err != nil {
			return 0, fmt.Errorf("open queue channel: %w", err)
		}
		r.queueCh = ch
	}

	q, err := r.queueCh.QueueDeclarePassive(queue, true, false, false, false, nil)
	if err != nil {
		_ = r.queueCh.Close()
		r.queueCh = nil
		return 0, fmt.Errorf("queue declare passive %s: %w", queue, err)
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
