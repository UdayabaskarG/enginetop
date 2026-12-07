package inference

import (
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// applySGLang fills engine stats from a SGLang /metrics scrape.
//
// Gauges such as gen_throughput, token_usage, and the request counters are
// published on every tensor-parallel rank. Those use the max series.
// Token counters and latency histograms are labeled by streaming mode, not by
// rank, so their series are summed.
func applySGLang(e *metrics.Engine, text Text, st *rateState, now time.Time) {
	if e.Model == "" {
		e.Model = text.FirstLabel("sglang:gen_throughput", "model_name")
	}
	if e.Model == "" {
		e.Model = text.FirstLabel("sglang:token_usage", "model_name")
	}

	gen, genOK := firstSum(text, "sglang:generation_tokens_total", "sglang:generation_tokens")
	rate, rateOK := st.PerSec("sglang.gen", gen, genOK, now)
	if v, ok := text.Max("sglang:gen_throughput"); ok {
		e.TokensPerSec = v
		e.TokensKnown = true
	} else if rateOK {
		e.TokensPerSec = rate
		e.TokensKnown = true
	}

	prompt, promptOK := firstSum(text, "sglang:prompt_tokens_total", "sglang:prompt_tokens")
	if v, ok := st.PerSec("sglang.prompt", prompt, promptOK, now); ok {
		e.PromptPerSec = v
		e.PromptKnown = true
	}

	if sec, ok := firstMean(text, st, now, "sglang:time_to_first_token_seconds"); ok {
		e.TTFT = time.Duration(sec * float64(time.Second))
		e.TTFTKnown = true
	}
	if sec, ok := firstMean(text, st, now,
		"sglang:request_time_per_output_token_seconds",
		"sglang:inter_token_latency_seconds",
	); ok {
		e.TPOT = time.Duration(sec * float64(time.Second))
		e.TPOTKnown = true
	}

	if v, ok := text.Max("sglang:token_usage"); ok {
		e.KVPercent = asPercent(v)
		e.KVKnown = true
	}
	if v, ok := text.Max("sglang:num_running_reqs"); ok {
		e.Running = int(v + 0.5)
		e.RunningKnown = true
	}
	if v, ok := text.Max("sglang:num_queue_reqs"); ok {
		e.Waiting = int(v + 0.5)
		e.WaitingKnown = true
	}
}
