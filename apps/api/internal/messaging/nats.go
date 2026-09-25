package messaging

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"

	"mira-stream/api/internal/metrics"
)

func Connect(url, credsFile string) (*nats.Conn, error) {
	options := []nats.Option{
		nats.Name("mira-api"),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2 * time.Second),
		nats.ReconnectBufSize(8 * 1024 * 1024),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			slog.Warn("nats disconnected", "error", err)
		}),
		nats.ReconnectHandler(func(conn *nats.Conn) {
			slog.Info("nats reconnected", "url", conn.ConnectedUrl())
		}),
	}

	if credsFile != "" {
		options = append(options, nats.UserCredentials(credsFile))
	}

	return nats.Connect(url, options...)
}

func Publish(conn *nats.Conn, subject string, message any) {
	data, err := json.Marshal(message)
	if err == nil {
		err = conn.Publish(subject, data)
	}
	if err != nil {
		metrics.NATSPublishErrors.Add(1)
		slog.Error("could not publish message", "subject", subject, "error", err)
	}
}
