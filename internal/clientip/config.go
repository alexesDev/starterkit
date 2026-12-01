package clientip

import (
	"net/netip"

	"starterkit/internal/confread"
)

const defaultTrusted = "127.0.0.1/32,::1/128"

type Config struct {
	Trusted []netip.Prefix
}

func (c *Config) Register(r *confread.Reader) {
	c.Trusted, _ = Parse(defaultTrusted)

	setTrusted := func(raw string) error {
		trusted, err := Parse(raw)
		if err != nil {
			return err
		}

		c.Trusted = trusted

		return nil
	}

	r.Func("trusted-proxies", defaultTrusted, "CIDRs whose X-Forwarded-For is believed; empty means never believe it", setTrusted)
}
