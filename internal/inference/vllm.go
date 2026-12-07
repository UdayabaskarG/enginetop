package inference

import (
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// applyVLLM fills engine stats from a vLLM /metrics scrape.
//
// Current vLLM exports KV cache as vllm:kv_cache_usage_perc and per-request
// TPOT as vllm:request_time_per_output_token_seconds. Older releases used
// vllm:gpu_cache_usage_perc and vllm:time_per_output_token_seconds. Both are
// accepted. Token counters are summed across series. The Prometheus client
// appends _total on the wire, and some builds already include it in the name,
// so both spellings are read.
func applyVLLM(e *metrics.Engine, text Text, st *rateState, now time.Time) {
	if e.Model == "" {
		e.Model = text.FirstLabel("vllm:num_requests_running", "model_name")
	}
	if e.Model == "" {
		e.Model = text.FirstLabel("vllm:generation_tokens_total", "model_name")
	}

	gen, genOK := firstSum(text, "vllm:generation_tokens_total", "vllm:generation_tokens")
	if v, ok := st.PerSec("vllm.gen", gen, genOK, now); ok {
		e.TokensPerSec = v
		e.TokensKnown = true
	}
	prompt, promptOK := firstSum(text, "vllm:prompt_tokens_total", "vllm:prompt_tokens")
	if v, ok := st.PerSec("vllm.prompt", prompt, promptOK, now); ok {
		e.PromptPerSec = v
		e.PromptKnown = true
	}

	if sec, ok := firstMean(text, st, now, "vllm:time_to_first_token_seconds"); ok {
		e.TTFT = time.Duration(sec * float64(time.Second))
		e.TTFTKnown = true
	}
	if sec, ok := firstMean(text, st, now,
		"vllm:request_time_per_output_token_seconds",
		"vllm:time_per_output_token_seconds",
		"vllm:inter_token_latency_seconds",
	); ok {
		e.TPOT = time.Duration(sec * float64(time.Second))
		e.TPOTKnown = true
	}

	if v, ok := firstMax(text, "vllm:kv_cache_usage_perc", "vllm:gpu_cache_usage_perc"); ok {
		e.KVPercent = asPercent(v)
		e.KVKnown = true
	}
	if v, ok := text.Sum("vllm:num_requests_running"); ok {
		e.Running = int(v + 0.5)
		e.RunningKnown = true
	}
	if v, ok := text.Sum("vllm:num_requests_waiting"); ok {
		e.Waiting = int(v + 0.5)
		e.WaitingKnown = true
	}
}

func firstMax(text Text, names ...string) (float64, bool) {
	for _, name := range names {
		if v, ok := text.Max(name); ok {
			return v, true
		}
	}
	return 0, false
}
