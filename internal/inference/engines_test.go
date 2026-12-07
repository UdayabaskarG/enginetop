package inference

import (
	"testing"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

func TestSGLangPrefersThroughputGauge(t *testing.T) {
	body := `
sglang:gen_throughput{model_name="qwen/qwen2.5-0.5b",tp_rank="0"} 128.4
sglang:gen_throughput{model_name="qwen/qwen2.5-0.5b",tp_rank="1"} 128.4
sglang:generation_tokens_total{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 1000
sglang:prompt_tokens_total{is_streaming="true",model_name="qwen/qwen2.5-0.5b"} 400
sglang:token_usage{model_name="qwen/qwen2.5-0.5b",tp_rank="0"} 0.78
sglang:token_usage{model_name="qwen/qwen2.5-0.5b",tp_rank="1"} 0.70
sglang:num_running_reqs{model_name="qwen/qwen2.5-0.5b",tp_rank="0"} 3
sglang:num_running_reqs{model_name="qwen/qwen2.5-0.5b",tp_rank="1"} 3
sglang:num_queue_reqs{model_name="qwen/qwen2.5-0.5b",tp_rank="0"} 1
sglang:time_to_first_token_seconds_sum{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 0.084
sglang:time_to_first_token_seconds_count{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 2
sglang:request_time_per_output_token_seconds_sum{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 0.036
sglang:request_time_per_output_token_seconds_count{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 2
`
	st := newRateState()
	now := time.Now()
	var e metrics.Engine
	applySGLang(&e, Parse(body), st, now)
	if e.TokensPerSec != 128.4 || !e.TokensKnown {
		t.Fatalf("tokens %+v", e)
	}
	if e.Model != "qwen/qwen2.5-0.5b" {
		t.Fatalf("model %s", e.Model)
	}
	if e.KVPercent != 78 || !e.KVKnown {
		t.Fatalf("kv %v", e.KVPercent)
	}
	if e.Running != 3 || e.Waiting != 1 {
		t.Fatalf("queue run=%d wait=%d", e.Running, e.Waiting)
	}
	if !e.TTFTKnown || e.TTFT.Round(time.Millisecond) != 42*time.Millisecond {
		t.Fatalf("ttft %s", e.TTFT)
	}
	if !e.TPOTKnown || e.TPOT.Round(time.Millisecond) != 18*time.Millisecond {
		t.Fatalf("tpot %s", e.TPOT)
	}

	body2 := `
sglang:gen_throughput{model_name="qwen/qwen2.5-0.5b",tp_rank="0"} 10
sglang:generation_tokens_total{is_streaming="false",model_name="qwen/qwen2.5-0.5b"} 3000
sglang:prompt_tokens_total{is_streaming="true",model_name="qwen/qwen2.5-0.5b"} 800
sglang:token_usage{tp_rank="0"} 0.10
sglang:time_to_first_token_seconds_sum{is_streaming="false"} 0.126
sglang:time_to_first_token_seconds_count{is_streaming="false"} 3
`
	var e2 metrics.Engine
	applySGLang(&e2, Parse(body2), st, now.Add(2*time.Second))
	if !e2.PromptKnown || e2.PromptPerSec != 200 {
		t.Fatalf("prompt %v %v", e2.PromptKnown, e2.PromptPerSec)
	}
	if !e2.TTFTKnown || e2.TTFT.Round(time.Millisecond) != 42*time.Millisecond {
		t.Fatalf("interval ttft %s", e2.TTFT)
	}
	if e2.TokensPerSec != 10 {
		t.Fatalf("gauge still wins: %v", e2.TokensPerSec)
	}
}

func TestVLLMLegacyAndCurrentNames(t *testing.T) {
	st := newRateState()
	now := time.Now()
	first := `
vllm:num_requests_running{model_name="meta-llama/Llama-3.1-8B"} 8
vllm:num_requests_waiting{model_name="meta-llama/Llama-3.1-8B"} 2
vllm:gpu_cache_usage_perc{model_name="meta-llama/Llama-3.1-8B"} 0.5
vllm:generation_tokens_total{model_name="meta-llama/Llama-3.1-8B"} 1000
vllm:prompt_tokens_total{model_name="meta-llama/Llama-3.1-8B"} 5000
vllm:time_to_first_token_seconds_sum{model_name="meta-llama/Llama-3.1-8B"} 4
vllm:time_to_first_token_seconds_count{model_name="meta-llama/Llama-3.1-8B"} 2
vllm:time_per_output_token_seconds_sum{model_name="meta-llama/Llama-3.1-8B"} 0.04
vllm:time_per_output_token_seconds_count{model_name="meta-llama/Llama-3.1-8B"} 2
`
	var e metrics.Engine
	applyVLLM(&e, Parse(first), st, now)
	if e.Model != "meta-llama/Llama-3.1-8B" || e.Running != 8 || e.Waiting != 2 {
		t.Fatalf("identity %+v", e)
	}
	if e.KVPercent != 50 {
		t.Fatalf("legacy kv %v", e.KVPercent)
	}
	if e.TokensKnown {
		t.Fatal("counter rate needs two scrapes")
	}
	if !e.TTFTKnown || e.TTFT.Round(time.Millisecond) != 2*time.Second {
		t.Fatalf("ttft %s", e.TTFT)
	}
	if !e.TPOTKnown || e.TPOT.Round(time.Millisecond) != 20*time.Millisecond {
		t.Fatalf("legacy tpot %s", e.TPOT)
	}

	second := `
vllm:num_requests_running{model_name="meta-llama/Llama-3.1-8B",engine="0"} 3
vllm:num_requests_running{model_name="meta-llama/Llama-3.1-8B",engine="1"} 5
vllm:kv_cache_usage_perc{model_name="meta-llama/Llama-3.1-8B",engine="0"} 0.25
vllm:kv_cache_usage_perc{model_name="meta-llama/Llama-3.1-8B",engine="1"} 0.80
vllm:generation_tokens_total{model_name="meta-llama/Llama-3.1-8B"} 3000
vllm:prompt_tokens_total{model_name="meta-llama/Llama-3.1-8B"} 5400
vllm:time_to_first_token_seconds_sum 5
vllm:time_to_first_token_seconds_count 3
vllm:request_time_per_output_token_seconds_sum 0.09
vllm:request_time_per_output_token_seconds_count 3
vllm:time_per_output_token_seconds_sum 9
vllm:time_per_output_token_seconds_count 3
`
	var e2 metrics.Engine
	applyVLLM(&e2, Parse(second), st, now.Add(2*time.Second))
	if e2.Running != 8 {
		t.Fatalf("summed running %d", e2.Running)
	}
	if e2.KVPercent != 80 {
		t.Fatalf("hottest kv %v", e2.KVPercent)
	}
	if !e2.TokensKnown || e2.TokensPerSec != 1000 {
		t.Fatalf("tok/s %v %v", e2.TokensKnown, e2.TokensPerSec)
	}
	if !e2.PromptKnown || e2.PromptPerSec != 200 {
		t.Fatalf("prompt %v", e2.PromptPerSec)
	}
	if e2.TTFT.Round(time.Millisecond) != time.Second {
		t.Fatalf("ttft interval %s", e2.TTFT)
	}
	// The current TPOT histogram is preferred over the legacy one.
	if e2.TPOT.Round(time.Millisecond) != 30*time.Millisecond {
		t.Fatalf("tpot %s", e2.TPOT)
	}
}
