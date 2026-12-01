package audit

import (
	"time"

	"starterkit/internal/confread"
)

type Config struct {
	Retention time.Duration
	PurgeSpec string
}

func DefaultConfig() Config {
	return Config{
		Retention: 30 * 24 * time.Hour,
		PurgeSpec: "0 4 * * *",
	}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	r.Duration(&c.Retention, "audit-retention", 0, "how long audit_log rows are kept; 0 disables the purge")
	r.String(&c.PurgeSpec, "audit-purge-spec", "cron spec for the audit retention sweep")
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("audit-purge-spec", c.PurgeSpec != "", "is empty")
}
