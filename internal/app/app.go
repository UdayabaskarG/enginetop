package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/config"
	"github.com/UdayabaskarG/enginetop/internal/gpu"
	"github.com/UdayabaskarG/enginetop/internal/inference"
	"github.com/UdayabaskarG/enginetop/internal/system"
	"github.com/UdayabaskarG/enginetop/internal/tui"
	"github.com/UdayabaskarG/enginetop/internal/version"
)

type options struct {
	config.Config
	help    bool
	version bool
}

func Run(args []string) error {
	opts, rest, err := parseArgs(args)
	if err != nil {
		return err
	}
	if opts.help {
		printHelp()
		return nil
	}
	if len(rest) == 0 {
		if opts.version {
			fmt.Println("enginetop", version.Version)
			return nil
		}
		return tui.Run(opts.Config)
	}

	switch rest[0] {
	case "help":
		printHelp()
		return nil
	case "version":
		if len(rest) != 1 {
			return fmt.Errorf("unknown command %q", strings.Join(rest, " "))
		}
		fmt.Println("enginetop", version.Version)
		return nil
	case "gpu":
		if len(rest) == 1 {
			return gpu.PrintSummary()
		}
		if len(rest) == 2 && rest[1] == "processes" {
			return gpu.PrintProcesses()
		}
		return fmt.Errorf("unknown command %q (try: enginetop gpu)", strings.Join(rest, " "))
	case "system":
		if len(rest) != 1 {
			return fmt.Errorf("unknown command %q", strings.Join(rest, " "))
		}
		return system.PrintSummary()
	case "inference":
		if len(rest) != 1 {
			return fmt.Errorf("unknown command %q", strings.Join(rest, " "))
		}
		return inference.PrintSummary(opts.SGLangURL, opts.VLLMURL)
	default:
		return fmt.Errorf("unknown command %q (try: enginetop help)", rest[0])
	}
}

func parseArgs(args []string) (options, []string, error) {
	opts := options{Config: config.Default()}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--sglang", "--vllm", "--interval":
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("%s needs a value", a)
			}
			val := args[i+1]
			i++
			switch a {
			case "--sglang":
				opts.SGLangURL = config.NormalizeURL(val, opts.SGLangURL)
			case "--vllm":
				opts.VLLMURL = config.NormalizeURL(val, opts.VLLMURL)
			case "--interval":
				d, err := time.ParseDuration(val)
				if err != nil {
					return opts, nil, fmt.Errorf("invalid interval %q", val)
				}
				if d < 250*time.Millisecond {
					return opts, nil, fmt.Errorf("interval %s is below 250ms", d)
				}
				opts.Interval = d
			}
		case "--help", "-h":
			opts.help = true
		case "--version", "-v":
			opts.version = true
		default:
			if strings.HasPrefix(a, "-") {
				return opts, nil, fmt.Errorf("unknown flag %q", a)
			}
			return opts, append([]string(nil), args[i:]...), nil
		}
	}
	return opts, nil, nil
}

func printHelp() {
	fmt.Printf(`EngineTop %s — Monitor Everything. Optimize Intelligence.

Usage:
  enginetop                         Interactive dashboard
  enginetop gpu                     NVIDIA GPU summary
  enginetop gpu processes           GPU compute processes
  enginetop system                  CPU, memory, disk, and network
  enginetop inference               SGLang and vLLM metrics
  enginetop version                 Show version
  enginetop help                    Show this help

Options:
  --sglang URL                  SGLang server (default http://127.0.0.1:30000)
  --vllm URL                    vLLM server (default http://127.0.0.1:8000)
  --interval 1s                 Dashboard refresh interval (minimum 250ms)

Environment:
  ENGINETOP_SGLANG_URL              Same as --sglang
  ENGINETOP_VLLM_URL                Same as --vllm

Dashboard keys:
  q quit    ? help    tab cycle panels    1-9 select GPU    0 or a all GPUs
  left/right or h/l change GPU    c m g n p sort    r reverse    / filter
  j/k scroll    +/- refresh interval    . refresh now

SGLang must be started with --enable-metrics. vLLM serves Prometheus
metrics on /metrics. Tokens/s, TTFT, TPOT, and KV-cache utilization are
shown when the server exports them.
`, version.Version)
}
