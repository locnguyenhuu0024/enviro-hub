package mqtt

import (
	"context"
	"errors"
	"log/slog"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
)

type Handler func(context.Context, string, []byte) error

func Connect(ctx context.Context, cfg config.MQTT, handle Handler, logger *slog.Logger) (paho.Client, error) {
	opts := paho.NewClientOptions().
		AddBroker(cfg.URL).
		SetClientID("svc-backend").
		SetUsername(cfg.Username).
		SetPassword(cfg.Password).
		SetProtocolVersion(4).
		SetCleanSession(false).
		SetAutoReconnect(true).
		SetAutoAckDisabled(true)
	// Register before connecting so queued messages in a persistent session are handled.
	opts.SetDefaultPublishHandler(func(_ paho.Client, msg paho.Message) {
		request, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if handle(request, msg.Topic(), msg.Payload()) == nil {
			msg.Ack()
		}
	})
	opts.SetOnConnectHandler(func(client paho.Client) {
		token := client.Subscribe(protocol.TopicFilter, 1, nil)
		if !token.WaitTimeout(10*time.Second) || token.Error() != nil {
			logger.Error("mqtt subscribe failed")
			return
		}
		if sub, ok := token.(*paho.SubscribeToken); ok && sub.Result()[protocol.TopicFilter] == 0x80 {
			logger.Error("mqtt subscription rejected")
		}
	})
	opts.SetConnectionLostHandler(func(_ paho.Client, _ error) {
		logger.Warn("mqtt connection lost")
	})
	client := paho.NewClient(opts)
	token := client.Connect()
	select {
	case <-ctx.Done():
		client.Disconnect(0)
		return nil, ctx.Err()
	case <-token.Done():
		if token.Error() != nil {
			return nil, errors.New("mqtt connect failed")
		}
		return client, nil
	}
}
