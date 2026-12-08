package tool

import (
	"fmt"
	"regexp"
	"strings"
)

var toolNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// PermissionPolicy is immutable after construction and safe for concurrent reads.
// A nil policy preserves the original unrestricted execution behavior.
// A non-nil zero value (or empty allowlist) denies every tool.
type PermissionPolicy struct {
	allowed map[string]struct{}
}

func NewAllowlist(names []string) (*PermissionPolicy, error) {
	allowed := make(map[string]struct{}, len(names))
	for _, name := range names {
		if !toolNamePattern.MatchString(name) {
			return nil, fmt.Errorf("%w: invalid allowed tool name %q", ErrInvalidConfig, name)
		}
		if _, exists := allowed[name]; exists {
			return nil, fmt.Errorf("%w: duplicate allowed tool name %q", ErrInvalidConfig, name)
		}
		allowed[name] = struct{}{}
	}
	return &PermissionPolicy{allowed: allowed}, nil
}

func (p *PermissionPolicy) Allows(name string) bool {
	if p == nil {
		return true
	}
	_, ok := p.allowed[name]
	return ok
}

// ParsePermissionPolicy parses trusted application configuration, never model input.
func ParsePermissionPolicy(mode, csv string) (*PermissionPolicy, error) {
	switch mode {
	case "", "unrestricted":
		if csv != "" {
			return nil, fmt.Errorf("%w: --allow-tools requires --tool-policy allowlist", ErrInvalidConfig)
		}
		return nil, nil
	case "allowlist":
		if csv == "" {
			return NewAllowlist(nil)
		}
		parts := strings.Split(csv, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return NewAllowlist(parts)
	default:
		return nil, fmt.Errorf("%w: unknown tool policy %q", ErrInvalidConfig, mode)
	}
}
