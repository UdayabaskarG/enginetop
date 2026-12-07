package inference

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// PrintSummary scrapes the configured servers and writes a text report.
func PrintSummary(sglangURL, vllmURL string) error {
	engines := New(sglangURL, vllmURL).Collect(context.Background())
	for _, e := range engines {
		fmt.Printf("%s  %s  %s\n", e.Name, statusWord(e), e.Endpoint)
		if e.Model != "" {
			fmt.Printf("  model   %s\n", e.Model)
		}
		fmt.Printf("  tok/s   %s\n", knownTok(e.TokensPerSec, e.TokensKnown))
		fmt.Printf("  prompt  %s\n", knownTok(e.PromptPerSec, e.PromptKnown))
		fmt.Printf("  TTFT    %s\n", knownLatency(e.TTFT, e.TTFTKnown))
		fmt.Printf("  TPOT    %s\n", knownLatency(e.TPOT, e.TPOTKnown))
		fmt.Printf("  KV      %s\n", knownPct(e.KVPercent, e.KVKnown))
		fmt.Printf("  running %s\n", knownCount(e.Running, e.RunningKnown))
		fmt.Printf("  waiting %s\n", knownCount(e.Waiting, e.WaitingKnown))
		if !e.Up {
			fmt.Printf("  note    %s\n", e.Status)
		}
	}
	return nil
}

func statusWord(e metrics.Engine) string {
	if e.Up {
		return "live"
	}
	return "down"
}

func knownTok(v float64, ok bool) string {
	if !ok {
		return "n/a"
	}
	return metrics.FormatTok(v) + " /s"
}

func knownLatency(d time.Duration, ok bool) string {
	if !ok {
		return "n/a"
	}
	return metrics.FormatLatency(d)
}

func knownPct(v float64, ok bool) string {
	if !ok {
		return "n/a"
	}
	return metrics.FormatPct(v)
}

func knownCount(n int, ok bool) string {
	if !ok {
		return "n/a"
	}
	return strconv.Itoa(n)
}
