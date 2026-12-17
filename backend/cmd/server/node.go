package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

var errNodeUsage = errors.New("usage: server node add <id> [--name --hardware --interval] | disable <id> | list | reset-epoch <id>")

func runNode(ctx context.Context, s *store.Store, args []string, out io.Writer) error {
	if args[0] == "list" {
		if len(args) != 1 {
			return errNodeUsage
		}
		nodes, err := s.ListNodes(ctx)
		if err != nil {
			return errors.New("list nodes failed")
		}
		for _, node := range nodes {
			lastSeen := "-"
			if node.LastSeenAt != nil {
				lastSeen = node.LastSeenAt.UTC().Format(time.RFC3339)
			}
			if _, err := fmt.Fprintf(out, "%s\t%t\t%s\n", node.ID, node.Enabled, lastSeen); err != nil {
				return err
			}
		}
		return nil
	}
	if len(args) < 2 || (args[0] != "add" && args[0] != "disable" && args[0] != "reset-epoch") {
		return errNodeUsage
	}
	id := args[1]
	if !protocol.ValidNodeID(id) {
		return errors.New("invalid node ID")
	}

	var err error
	switch args[0] {
	case "add":
		opts := flag.NewFlagSet("node add", flag.ContinueOnError)
		opts.SetOutput(io.Discard)
		name := opts.String("name", "", "node name")
		hardware := opts.String("hardware", "", "node hardware")
		interval := opts.Int("interval", 60, "sample interval in seconds")
		if err := opts.Parse(args[2:]); err != nil || opts.NArg() != 0 {
			return errNodeUsage
		}
		if *interval < 1 || *interval > 86400 {
			return errors.New("interval must be 1 to 86400 seconds")
		}
		err = s.AddNode(ctx, id, *name, *hardware, *interval)
	case "disable":
		if len(args) != 2 {
			return errNodeUsage
		}
		err = s.DisableNode(ctx, id)
	case "reset-epoch":
		if len(args) != 2 {
			return errNodeUsage
		}
		err = s.ResetEpoch(ctx, id)
	}
	switch {
	case errors.Is(err, store.ErrNodeExists), errors.Is(err, store.ErrUnknownNode):
		return err
	case err != nil:
		return errors.New("node " + args[0] + " failed")
	default:
		return nil
	}
}
