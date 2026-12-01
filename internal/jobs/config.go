package jobs

import (
	"time"

	"starterkit/internal/confread"
)

type Config struct {
	RunsRetention time.Duration
	RunsPurgeSpec string
}

func DefaultConfig() Config {
	return Config{
		RunsRetention: 14 * 24 * time.Hour,
		RunsPurgeSpec: "45 4 * * *",
	}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	r.Duration(&c.RunsRetention, "job-runs-retention", 0, "how long job_runs rows are kept; 0 disables the purge")
	r.String(&c.RunsPurgeSpec, "job-runs-purge-spec", "cron spec for the job_runs retention sweep")
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("job-runs-purge-spec", c.RunsPurgeSpec != "", "is empty")
}
