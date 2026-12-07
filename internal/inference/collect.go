package inference

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// Collector polls SGLang and vLLM Prometheus endpoints.
type Collector struct {
	sglangURL string
	vllmURL   string
	client    *http.Client

	mu     sync.Mutex
	states map[string]*rateState
	models map[string]modelCache
}

type modelCache struct {
	name string
	at   time.Time
}

type scrapeFunc func(*metrics.Engine, Text, *rateState, time.Time)

// New polls the given server roots. A root may already end in /metrics.
func New(sglangURL, vllmURL string) *Collector {
	return &Collector{
		sglangURL: sglangURL,
		vllmURL:   vllmURL,
		client: &http.Client{
			Timeout: 1200 * time.Millisecond,
		},
		states: map[string]*rateState{},
		models: map[string]modelCache{},
	}
}

// Collect scrapes both servers. A down server is still returned so the
// dashboard can show where it looked.
func (c *Collector) Collect(ctx context.Context) []metrics.Engine {
	out := make([]metrics.Engine, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		out[0] = c.scrape(ctx, "sglang", "SGLang", c.sglangURL, "sglang:", applySGLang)
	}()
	go func() {
		defer wg.Done()
		out[1] = c.scrape(ctx, "vllm", "vLLM", c.vllmURL, "vllm:", applyVLLM)
	}()
	wg.Wait()
	return out
}

func (c *Collector) scrape(ctx context.Context, kind, name, base, prefix string, apply scrapeFunc) metrics.Engine {
	metricsURL, root := splitEndpoint(base)
	e := metrics.Engine{
		Kind:     kind,
		Name:     name,
		Endpoint: metricsURL,
		Status:   "not reachable",
	}
	body, status, err := c.get(ctx, metricsURL)
	if err != nil {
		e.Status = statusText(status, err)
		return e
	}
	text := Parse(body)
	if !text.HasPrefix(prefix) {
		e.Status = "no " + name + " metrics"
		return e
	}
	e.Up = true
	e.Status = "live"
	now := time.Now()
	st := c.state(kind)
	apply(&e, text, st, now)
	if model := c.modelName(ctx, kind, root); model != "" {
		e.Model = model
	}
	return e
}

func (c *Collector) state(kind string) *rateState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.states[kind]
	if st == nil {
		st = newRateState()
		c.states[kind] = st
	}
	return st
}

func (c *Collector) modelName(ctx context.Context, kind, root string) string {
	c.mu.Lock()
	if ent, ok := c.models[kind]; ok && ent.name != "" && time.Since(ent.at) < 30*time.Second {
		c.mu.Unlock()
		return ent.name
	}
	c.mu.Unlock()

	name := fetchModel(ctx, c.client, root)
	if name == "" {
		return ""
	}
	c.mu.Lock()
	c.models[kind] = modelCache{name: name, at: time.Now()}
	c.mu.Unlock()
	return name
}

func (c *Collector) get(ctx context.Context, url string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "enginetop")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", resp.StatusCode, errNotFound
	}
	if resp.StatusCode >= 400 {
		return "", resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(body), resp.StatusCode, nil
}

var errNotFound = errors.New("metrics not enabled")

func statusText(code int, err error) string {
	if errors.Is(err, errNotFound) || code == http.StatusNotFound {
		return "metrics not enabled"
	}
	if err != nil {
		msg := err.Error()
		if strings.HasPrefix(msg, "HTTP ") {
			return msg
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timed out"
	}
	if err == nil {
		return "not reachable"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "connection refused"):
		return "not reachable"
	case strings.Contains(msg, "no such host"):
		return "host not found"
	default:
		return "not reachable"
	}
}

func splitEndpoint(raw string) (metricsURL, root string) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "/")
	if raw == "" {
		raw = "http://127.0.0.1"
	}
	if strings.HasSuffix(raw, "/metrics") {
		return raw, strings.TrimSuffix(raw, "/metrics")
	}
	return raw + "/metrics", raw
}

func fetchModel(ctx context.Context, client *http.Client, root string) string {
	ctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/v1/models", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "enginetop")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return ""
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return ""
	}
	ids := make([]string, 0, len(payload.Data))
	for _, d := range payload.Data {
		if d.ID != "" {
			ids = append(ids, d.ID)
		}
	}
	return strings.Join(ids, ", ")
}
