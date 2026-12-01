package notifier

import (
	"starterkit/internal/confread"
)

type Config struct {
	From   Address
	Origin Origin
}

func DefaultConfig() Config {
	return Config{From: "noreply@example.invalid"}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	setFrom := func(raw string) error {
		c.From = Address(raw)

		return nil
	}

	r.Func("notifier-from", string(c.From), "sender address every notice is delivered from", setFrom)
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("notifier-from", c.From != "", "is empty")
}
