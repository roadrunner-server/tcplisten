package tcplisten

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
)

// Addresses holds one or more listen addresses decoded from a single string or a list of strings.
// An empty value leaves address selection to each plugin's default behavior.
type Addresses struct {
	values []string
}

// NewAddresses builds an Addresses value from explicit address strings.
func NewAddresses(addrs ...string) Addresses {
	if len(addrs) == 0 {
		return Addresses{}
	}
	return Addresses{values: slices.Clone(addrs)}
}

// UnmarshalMapstructure implements mapstructure.Unmarshaler without importing mapstructure.
// Struct decoding bypasses Viper's comma-splitting slice hook so paths with commas remain intact.
func (a *Addresses) UnmarshalMapstructure(v any) error {
	a.values = nil

	switch raw := v.(type) {
	case nil:
		return nil
	case string:
		if raw == "" {
			return nil
		}
		a.values = []string{raw}
		return nil
	case []string:
		if len(raw) == 0 {
			return nil
		}
		for i, item := range raw {
			if item == "" {
				return fmt.Errorf("listen address at index %d must not be empty", i)
			}
		}
		a.values = slices.Clone(raw)
		return nil
	case []any:
		if len(raw) == 0 {
			return nil
		}
		res := make([]string, len(raw))
		for i, item := range raw {
			addr, ok := item.(string)
			if !ok {
				return fmt.Errorf("listen address at index %d must be a string, got %T", i, item)
			}
			if addr == "" {
				return fmt.Errorf("listen address at index %d must not be empty", i)
			}
			res[i] = addr
		}
		a.values = res
		return nil
	default:
		return fmt.Errorf("listen address must be a string or list of strings, got %T", v)
	}
}

// Slice returns a copy of the configured address strings.
func (a Addresses) Slice() []string {
	return slices.Clone(a.values)
}

// First returns the first address string, or an empty string when none are set.
func (a Addresses) First() string {
	if len(a.values) == 0 {
		return ""
	}
	return a.values[0]
}

// Len returns the number of configured addresses.
func (a Addresses) Len() int {
	return len(a.values)
}

// IsEmpty reports whether no addresses are configured.
func (a Addresses) IsEmpty() bool {
	return len(a.values) == 0
}

// String formats the configured addresses for logs and diagnostics.
func (a Addresses) String() string {
	switch len(a.values) {
	case 0:
		return ""
	case 1:
		return a.values[0]
	default:
		return strings.Join(a.values, ", ")
	}
}

// LogValue implements slog.LogValuer so structured logs print address strings directly.
func (a Addresses) LogValue() slog.Value {
	return slog.StringValue(a.String())
}

// ValidateAddresses verifies that addresses is non-empty, has no empty items, and has no duplicate endpoints.
func ValidateAddresses(addresses []string) error {
	if len(addresses) == 0 {
		return errors.New("at least one listen address is required")
	}

	seen := make(map[string]struct{}, len(addresses))
	for i, addr := range addresses {
		if addr == "" {
			return fmt.Errorf("listen address at index %d must not be empty", i)
		}
		key, checkDup := canonicalAddress(addr)
		if !checkDup {
			continue
		}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate listen address %q", addr)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func canonicalAddress(addr string) (key string, checkDup bool) {
	network, path, prefixed := strings.Cut(addr, "://")
	if prefixed {
		if network == unixNetwork {
			return "unix://" + path, true
		}
		if network != tcpNetwork {
			return addr, true
		}
		addr = path
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "tcp://" + addr, true
	}
	// Multiple ephemeral :0 addresses may bind distinct OS-assigned ports.
	if port == "0" {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	return "tcp://" + net.JoinHostPort(host, port), true
}
