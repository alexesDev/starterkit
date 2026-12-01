package metrics

import (
	"time"

	"starterkit/internal/confread"
)

type Config struct {
	Addr           string
	Path           string
	Namespace      string
	UpdateInterval time.Duration
}

func DefaultConfig() Config {
	return Config{
		Addr:           "127.0.0.1:7302",
		Path:           "/metrics",
		Namespace:      "starterkit",
		UpdateInterval: 30 * time.Second,
	}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	r.String(&c.Addr, "metrics-addr", "listener for the Prometheus endpoint")
	r.Duration(&c.UpdateInterval, "metrics-interval", time.Second, "how often gauges are refreshed")
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("metrics-addr", c.Addr != "", "is empty")
}
