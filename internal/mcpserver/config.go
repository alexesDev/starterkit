package mcpserver

import (
	"errors"
	"strconv"

	"starterkit/internal/confread"
)

type Version string

type Config struct {
	ResponseChars int
	Version       Version
}

func DefaultConfig() Config {
	return Config{ResponseChars: 20000}
}

func (c *Config) Register(r *confread.Reader) {
	*c = DefaultConfig()

	set := func(raw string) error {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return errors.New("must be a whole number of characters")
		}

		c.ResponseChars = value

		return nil
	}

	r.Func("mcp-response-chars", strconv.Itoa(c.ResponseChars), "longest GraphQL answer an MCP tool returns before cutting it", set)
}

func (c *Config) Check(r *confread.Reader) {
	r.Require("mcp-response-chars", c.ResponseChars > 0, "must be positive")
}
