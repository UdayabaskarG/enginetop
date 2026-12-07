package engine

import (
	"context"
	"testing"

	"github.com/UdayabaskarG/enginetop/internal/config"
)

func TestCollectSmoke(t *testing.T) {
	snap := New(config.Default()).Collect(context.Background())
	if snap.Host.Hostname == "" && snap.Host.MemTotal == 0 {
		t.Fatalf("host %+v (%s)", snap.Host, snap.HostError)
	}
	if len(snap.Processes) == 0 {
		t.Fatal("expected at least one process")
	}
	if len(snap.Engines) != 2 {
		t.Fatalf("engines %d", len(snap.Engines))
	}
	if snap.Engines[0].Kind != "sglang" || snap.Engines[1].Kind != "vllm" {
		t.Fatalf("kinds %+v", snap.Engines)
	}
}
