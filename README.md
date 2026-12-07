# EngineTop

**Monitor Everything. Optimize Intelligence.**

[![Release](https://img.shields.io/github/v/release/UdayabaskarG/enginetop)](https://github.com/UdayabaskarG/enginetop/releases)
[![License](https://img.shields.io/github/license/UdayabaskarG/enginetop)](LICENSE)
[![Go Version](https://img.shields.io/github/go-mod/go-version/UdayabaskarG/enginetop)](go.mod)
[![GitHub Stars](https://img.shields.io/github/stars/UdayabaskarG/enginetop)](https://github.com/UdayabaskarG/enginetop/stargazers)

**EngineTop** is an open-source, local-first terminal command center for AI infrastructure. It brings GPU, system, process, and LLM inference visibility into one fast CLI/TUI.

Built for developers, AI engineers, and infrastructure teams running GPU workloads, LLM inference servers, and self-hosted AI platforms.

## Features

- **GPU Monitoring:** NVIDIA GPU discovery, utilization, memory, temperature, power, clocks, and process visibility.
- **System Monitoring:** CPU, RAM, load average, disk I/O, network activity, and process statistics.
- **Interactive Dashboard:** Live terminal interface with GPU selection, process sorting, filtering, and historical graphs.
- **LLM Inference Monitoring:** SGLang and vLLM metrics, including tokens/sec, TTFT, TPOT, and KV-cache metrics where exposed by the inference engine.
- **Cross-platform System Metrics:** Linux and macOS support for host-level monitoring.
- **Local-first Architecture:** No server, database, or external monitoring platform required for basic monitoring.

Metric availability depends on hardware, drivers, permissions, and collector support. NVIDIA GPU monitoring requires `nvidia-smi` on the host.

## Installation

### Homebrew (macOS)

Install the release binary with Homebrew. This does not install Go:

```bash
brew install UdayabaskarG/enginetop/enginetop
```

### Ubuntu

Install the release package with apt. This does not install Go. EngineTop is not in the Ubuntu archives, so apt installs the `.deb` from the latest GitHub release:

```bash
sudo apt update
sudo apt install -y curl ca-certificates

arch=$(dpkg --print-architecture)
curl -fsSL -o /tmp/enginetop.deb \
  "https://github.com/UdayabaskarG/enginetop/releases/latest/download/enginetop_linux_${arch}.deb"
sudo apt install -y /tmp/enginetop.deb
```

GPU metrics also need `nvidia-smi` from the NVIDIA driver. Host metrics work without it.

### Download a Binary

Download the latest release for your operating system and architecture:

**[Download EngineTop Releases](https://github.com/UdayabaskarG/enginetop/releases)**

Available release targets:

- macOS — Apple Silicon (ARM64)
- macOS — Intel (AMD64)
- Linux — ARM64
- Linux — AMD64

### Build from Source

Requirements: Go 1.26 or later.

```bash
git clone https://github.com/UdayabaskarG/enginetop.git
cd enginetop

go build -o enginetop ./cmd/enginetop

./enginetop
```

## Quick Start

Launch the interactive dashboard:

```bash
enginetop
```

Display GPU information:

```bash
enginetop gpu
```

Display GPU-consuming processes:

```bash
enginetop gpu processes
```

Display system information:

```bash
enginetop system
```

Display LLM inference metrics:

```bash
enginetop inference
```

Display the installed version:

```bash
enginetop version
```

Show available commands and options:

```bash
enginetop help
```

## Dashboard Controls

| Key | Action |
|---|---|
| `q` | Quit |
| `?` | Show help |
| `Tab` | Cycle panels |
| `1-9` | Select GPU |
| `0` or `a` | Show all GPUs |
| `← / →` or `h / l` | Change GPU |
| `c / m / g / n / p` | Sort processes |
| `r` | Reverse sort order |
| `/` | Filter processes |
| `j / k` | Scroll |
| `+ / -` | Change refresh interval |
| `.` | Refresh now |

The terminal UI displays snapshots provided by the monitoring engine. Metric collection happens independently of the UI layer.

## LLM Inference Monitoring

EngineTop provides monitoring integrations for self-hosted LLM inference engines.

### Supported Engines

| Inference Engine | Integration |
|---|---|
| SGLang | Metrics endpoint |
| vLLM | Prometheus metrics endpoint |
| Ollama | Planned |

### Configure Inference Endpoints

Connect to an SGLang server:

```bash
enginetop --sglang http://127.0.0.1:30000
```

Connect to a vLLM server:

```bash
enginetop --vllm http://127.0.0.1:8000
```

Monitor both endpoints:

```bash
enginetop --sglang http://127.0.0.1:30000 \
          --vllm http://127.0.0.1:8000
```

You can also configure the endpoints using environment variables:

```bash
export ENGINETOP_SGLANG_URL=http://127.0.0.1:30000
export ENGINETOP_VLLM_URL=http://127.0.0.1:8000
```

Set the dashboard refresh interval:

```bash
enginetop --interval 500ms
```

**SGLang:** Start the inference server with `--enable-metrics` to expose its metrics endpoint.

**vLLM:** Prometheus metrics are exposed through the server's `/metrics` endpoint.

Available inference metrics depend on the engine, server configuration, and exposed metrics.

## CLI Reference

| Command | Description |
|---|---|
| `enginetop` | Launch interactive terminal dashboard |
| `enginetop gpu` | Display GPU summary |
| `enginetop gpu processes` | Display GPU-consuming processes |
| `enginetop system` | Display CPU, RAM, disk, and network information |
| `enginetop inference` | Display SGLang and vLLM inference metrics |
| `enginetop version` | Display installed version |
| `enginetop help` | Display command help |

### Planned Commands

| Command | Description |
|---|---|
| `enginetop diagnose` | Run infrastructure health checks |
| `enginetop record` | Record and replay diagnostic sessions |
| `enginetop export` | Export metrics and reports |

## Architecture

EngineTop separates metric collection from presentation. Collectors gather information, the monitoring engine assembles snapshots, and the terminal interface renders the results.

```text
                EngineTop CLI / TUI
                         |
               Metrics & Event Model
                         |
        +----------------+----------------+
        |                |                |
   GPU Collector   System Collector  Inference Adapters
   nvidia-smi      Host Metrics      SGLang / vLLM
        |                |                |
        +----------------+----------------+
                         |
                Recorder / Exporters
                  JSON / Prometheus
                         |
                 Optional Integration
                    InferenceOps
```

## EngineTop and InferenceOps

EngineTop complements [InferenceOps](https://github.com/UdayabaskarG/InferenceOps), a separate project focused on centralized LLM infrastructure management.

The two projects have different responsibilities:

| EngineTop | InferenceOps |
|---|---|
| Local CLI/TUI monitoring | Centralized web dashboard |
| On-host GPU and system visibility | Multi-server visibility |
| Process-level diagnostics | User attribution and quotas |
| Inference metrics | Analytics and management |
| Lightweight monitoring | Centralized operations |

The long-term direction is to integrate EngineTop with InferenceOps through an optional exporter or agent API without duplicating their primary interfaces.

## Repository Structure

```text
enginetop/
├── cmd/
│   └── enginetop/          # CLI entry point
├── internal/
│   ├── app/                # Command orchestration
│   ├── gpu/                # NVIDIA GPU collector
│   ├── system/             # Host system metrics
│   ├── process/            # Process sorting and GPU attribution
│   ├── engine/             # Snapshot assembly and graph history
│   ├── tui/                # Bubble Tea + Lip Gloss dashboard
│   └── inference/          # SGLang and vLLM adapters
├── docs/
├── scripts/
├── go.mod
└── README.md
```

## Roadmap

- [x] **v0.1** — GPU discovery, utilization, memory, temperature, power, CPU/RAM, and process monitoring.
- [x] **v0.2** — Interactive TUI, GPU selection, process sorting, and live graphs.
- [x] **v0.3** — SGLang and vLLM adapters, tokens/sec, TTFT, TPOT, and KV-cache metrics.
- [ ] **v0.4** — Diagnostics, session recording, and JSON export.
- [ ] **v0.5** — NVIDIA DCGM advanced metrics and InferenceOps integration.
- [ ] **v1.0** — Stable collector interfaces, extensibility, and comprehensive documentation.

### Future Capabilities

- NVIDIA DCGM advanced GPU profiling and telemetry.
- Ollama inference integration.
- Optional Prometheus and OpenTelemetry exporters.
- Diagnostic reports and health recommendations.
- Session recording and replay.
- Portable diagnostic bundles.
- Optional centralized monitoring through InferenceOps.

## Development Principles

1. **Local-first:** Basic monitoring must work without a server or database.
2. **Performance:** Keep resource overhead low and terminal rendering responsive.
3. **Honest metrics:** Explicitly report unsupported or unavailable measurements.
4. **Safe by default:** Monitoring is read-only; destructive actions require explicit confirmation.
5. **Extensible:** Collectors and inference engines use small interfaces.
6. **Linux-first:** Prioritize Ubuntu and NVIDIA H100/DGX environments while maintaining cross-platform system monitoring.

## Contributing

Contributions, bug reports, feature requests, and ideas are welcome!

1. Fork the repository.
2. Create a feature branch.
3. Make your changes.
4. Add tests where appropriate.
5. Run the relevant tests.
6. Open a pull request describing your changes.

For major features or architectural changes, please open an issue first so the design can be discussed.

## License

EngineTop is licensed under the **Apache License 2.0**.

See [LICENSE](LICENSE) for details.

---

If you find EngineTop useful, consider giving the project a ⭐ on GitHub!

**Links:** [GitHub Repository](https://github.com/UdayabaskarG/enginetop) · [Releases](https://github.com/UdayabaskarG/enginetop/releases) · [Report an Issue](https://github.com/UdayabaskarG/enginetop/issues)
