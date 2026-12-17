package main

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const mqttTimeout = 5 * time.Second

type credentials struct {
	username, password string
}

func readCredentials(dir, nodeID string) (credentials, error) {
	file, err := os.Open(filepath.Join(dir, nodeID+".env"))
	if err != nil {
		return credentials{}, errors.New("could not open credential file")
	}
	defer file.Close()

	var creds credentials
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := lines.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return credentials{}, errors.New("invalid credential file line")
		}
		switch key {
		case "MQTT_USERNAME":
			creds.username = value
		case "MQTT_PASSWORD":
			creds.password = value
		}
	}
	if lines.Err() != nil {
		return credentials{}, errors.New("could not read credential file")
	}
	if creds.username == "" || creds.password == "" {
		return credentials{}, errors.New("credential file requires MQTT_USERNAME and MQTT_PASSWORD")
	}
	return creds, nil
}

type session struct {
	node  nodeState
	creds credentials
}

func send(ctx context.Context, client mqtt.Client, msg Publish) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	token := client.Publish(msg.Topic, msg.QoS, msg.Retain, msg.Payload)
	timeout := time.NewTimer(mqttTimeout)
	defer timeout.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timeout.C:
		return errors.New("MQTT publish timed out")
	case <-token.Done():
		if token.Error() != nil {
			return errors.New("MQTT publish failed")
		}
		return nil
	}
}

func (s *session) run(ctx context.Context, opts options, index int) error {
	if ctx.Err() != nil {
		return nil
	}
	lost := make(chan struct{}, 1)
	offline := s.node.status("offline")
	config := mqtt.NewClientOptions().
		AddBroker(opts.broker).
		SetClientID(s.node.id).
		SetUsername(s.creds.username).
		SetPassword(s.creds.password).
		SetProtocolVersion(4).
		SetAutoReconnect(false).
		SetConnectTimeout(mqttTimeout).
		SetWriteTimeout(mqttTimeout).
		SetBinaryWill(offline.Topic, offline.Payload, offline.QoS, offline.Retain).
		SetConnectionLostHandler(func(_ mqtt.Client, _ error) {
			select {
			case lost <- struct{}{}:
			default:
			}
		})
	client := mqtt.NewClient(config)
	if token := client.Connect(); !token.WaitTimeout(mqttTimeout) || token.Error() != nil {
		client.Disconnect(250)
		return errors.New("MQTT connection failed or timed out")
	}
	defer func() {
		if client.IsConnectionOpen() {
			if err := send(context.Background(), client, offline); err != nil {
				slog.Warn("could not publish offline status", "node_id", s.node.id)
			}
		}
		client.Disconnect(250)
	}()

	rng := rand.New(rand.NewPCG(opts.seed, uint64(index)))
	s.node.initialize(opts.scenario, rng, time.Now())
	for _, msg := range []Publish{s.node.metadata(opts.interval), s.node.status("online")} {
		if err := send(ctx, client, msg); err != nil {
			return err
		}
	}
	slog.Info("node connected", "node_id", s.node.id, "scenario", opts.scenario)
	ticker := time.NewTicker(opts.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-lost:
			return errors.New("MQTT connection lost")
		case now := <-ticker.C:
			for _, msg := range Generate(opts.scenario, &s.node, rng, now) {
				if err := send(ctx, client, msg); err != nil {
					return err
				}
			}
		}
	}
}
