package main

import (
	"context"
	"io"
	"testing"
)

func TestServeRequiresAPIToken(t *testing.T) {
	t.Setenv("API_TOKEN", "")
	err := run(context.Background(), []string{"serve"}, io.Discard, io.Discard)
	if err == nil || err.Error() != "API_TOKEN is required" {
		t.Fatalf("serve without API_TOKEN returned %v", err)
	}
}
