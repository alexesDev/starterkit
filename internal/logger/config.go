package logger

import (
	"errors"

	"github.com/rs/zerolog"

	"starterkit/internal/confread"
)

type Config struct {
	Level zerolog.Level
}

func DefaultConfig() Config {
	return Config{Level: zerolog.InfoLevel}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	setLevel := func(raw string) error {
		level, err := zerolog.ParseLevel(raw)
		if err != nil || raw == "" {
			return errors.New("must be debug, info, warn or error")
		}

		c.Level = level

		return nil
	}

	r.Func("log-level", c.Level.String(), "debug|info|warn|error", setLevel)
}
