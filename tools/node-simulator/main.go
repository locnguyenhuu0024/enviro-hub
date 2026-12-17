package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/protocol"
)

type options struct {
	broker, credDir, prefix, scenario string
	nodes, triggerAfter               int
	seed                              uint64
	interval, duration                time.Duration
	metrics                           []protocol.MetricType
}

func parseOptions(args []string) (options, error) {
	var opts options
	var keys string
	flags := flag.NewFlagSet("node-simulator", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.broker, "broker", "tcp://127.0.0.1:1883", "MQTT broker URL")
	flags.StringVar(&opts.credDir, "cred-dir", "", "directory with one <node_id>.env per node")
	flags.IntVar(&opts.nodes, "nodes", 1, "number of nodes")
	flags.StringVar(&opts.prefix, "prefix", "sim-", "node ID prefix")
	flags.DurationVar(&opts.interval, "interval", 10*time.Second, "sample and heartbeat interval")
	flags.StringVar(&keys, "metrics", "temperature,humidity", "comma-separated metric keys")
	flags.Uint64Var(&opts.seed, "seed", 1, "random seed")
	flags.DurationVar(&opts.duration, "duration", 0, "run duration (zero waits for SIGINT)")
	flags.StringVar(&opts.scenario, "scenario", "normal", "telemetry scenario")
	flags.IntVar(&opts.triggerAfter, "trigger-after", 10, "telemetry count before reboot or boot regression")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(os.Stderr)
			flags.PrintDefaults()
			return opts, err
		}
		return opts, errors.New("invalid command-line flags")
	}
	if flags.NArg() != 0 {
		return opts, errors.New("unexpected positional arguments")
	}
	if opts.nodes < 1 || opts.nodes > 999 {
		return opts, errors.New("--nodes must be between 1 and 999")
	}
	if opts.interval <= 0 || opts.interval > 24*time.Hour || opts.duration < 0 {
		return opts, errors.New("--interval must be positive and at most 24h, and --duration must be nonnegative")
	}
	if opts.credDir == "" {
		return opts, errors.New("--cred-dir is required")
	}
	if (opts.scenario == "reboot" || opts.scenario == "boot_regression") &&
		(opts.triggerAfter < 1 || uint64(opts.triggerAfter) > uint64(^uint32(0))) {
		return opts, errors.New("--trigger-after must be between 1 and 4294967295")
	}
	switch opts.scenario {
	case "normal", "duplicate", "out_of_order", "reboot", "unsynced_clock", "sensor_error",
		"malformed", "oversize", "topic_mismatch", "burst_replay", "boot_regression":
	default:
		return opts, errors.New("unknown --scenario")
	}
	broker, err := url.Parse(opts.broker)
	if err != nil || broker.Hostname() == "" || broker.User != nil {
		return opts, errors.New("--broker must be a broker URL without embedded credentials")
	}
	switch broker.Scheme {
	case "tcp", "mqtt", "ssl", "tls", "mqtts", "tcps", "ws", "wss":
	default:
		return opts, errors.New("unsupported --broker scheme")
	}

	registry, err := protocol.MetricTypes()
	if err != nil {
		return opts, fmt.Errorf("load metric registry: %w", err)
	}
	available := make(map[string]protocol.MetricType, len(registry))
	for _, definition := range registry {
		available[definition.Key] = definition
	}
	for _, key := range strings.Split(keys, ",") {
		key = strings.TrimSpace(key)
		definition, ok := available[key]
		if !ok {
			return opts, errors.New("--metrics contains a key outside the protocol registry")
		}
		delete(available, key)
		opts.metrics = append(opts.metrics, definition)
	}
	if len(opts.metrics) > 32 {
		return opts, errors.New("--metrics supports at most 32 keys")
	}
	return opts, nil
}

func (opts options) nodeID(number int) string {
	return fmt.Sprintf("%s%03d", opts.prefix, number)
}

func (opts options) prepare() ([]session, error) {
	sessions := make([]session, opts.nodes)
	for i := range sessions {
		node := nodeState{
			id: opts.nodeID(i + 1), mismatchID: opts.nodeID((i+1)%opts.nodes + 1),
			metrics: opts.metrics, triggerAfter: opts.triggerAfter,
		}
		if opts.nodes == 1 {
			node.mismatchID = opts.nodeID(2)
		}
		if err := protocol.Validate(protocol.KindStatus, node.status("offline").Payload); err != nil {
			return nil, errors.New("--prefix produces a node ID outside the protocol schema")
		}
		creds, err := readCredentials(opts.credDir, node.id)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", node.id, err)
		}
		sessions[i] = session{node, creds}
	}
	return sessions, nil
}

func run(args []string) error {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}
	sessions, err := opts.prepare()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if opts.duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.duration)
		defer cancel()
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var workers sync.WaitGroup
	for i := range sessions {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := sessions[i].run(ctx, opts, i); err != nil && ctx.Err() == nil {
				cancel(fmt.Errorf("node %s: %w", sessions[i].node.id, err))
			}
		}()
	}
	workers.Wait()
	cause := context.Cause(ctx)
	if cause == context.Canceled || cause == context.DeadlineExceeded {
		return nil
	}
	return cause
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("simulator stopped", "error", err)
		os.Exit(1)
	}
}
