package backup

import (
	"starterkit/internal/confread"
)

type Config struct {
	Dir  string
	Spec string
	Keep int
}

func DefaultConfig() Config {
	return Config{
		Spec: "30 3 * * *",
		Keep: 7,
	}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	r.String(&c.Dir, "backup-dir", "directory the database is copied into; empty means a backups directory beside the database")
	r.String(&c.Spec, "backup-spec", "cron spec for the database copy")
	r.Int(&c.Keep, "backup-keep", 0, "how many copies are kept; 0 disables the copy")
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("backup-spec", c.Spec != "", "is empty")
}

func (c *Config) Enabled() bool {
	return c.Keep > 0
}
