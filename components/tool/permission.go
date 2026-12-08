package tool

import (
	"fmt"
	"regexp"
	"strings"

	"hino/schema"
)

var toolNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// PermissionPolicy is immutable after construction and safe for concurrent reads.
// A nil policy preserves the original unrestricted execution behavior.
// A non-nil zero value (or empty allowlist) denies every tool.
type PermissionPolicy struct {
	allowed map[string]struct{}
	mode    PermissionMode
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

// Allows is retained for the SDK name allowlist. Mode policies require Decide.
func (p *PermissionPolicy) Allows(name string) bool {
	if p == nil {
		return true
	}
	_, ok := p.allowed[name]
	return ok
}

// PermissionMode is product-level authorization, independent of tool names.
type PermissionMode string

const (
	ModeReadOnly PermissionMode = "readonly"
	ModeApproval PermissionMode = "approval"
	ModeAuto     PermissionMode = "auto"
)

type Decision uint8

const (
	Deny Decision = iota
	Allow
	Ask
)

func NewModePolicy(mode PermissionMode) (*PermissionPolicy, error) {
	switch mode {
	case ModeReadOnly, ModeApproval, ModeAuto:
		return &PermissionPolicy{mode: mode}, nil
	default:
		return nil, fmt.Errorf("%w: unknown permission mode %q", ErrInvalidConfig, mode)
	}
}

// Decide uses trusted registration metadata. Unclassified tools require approval
// even in auto mode. A nil policy remains unrestricted for SDK compatibility.
func (p *PermissionPolicy) Decide(info schema.ToolInfo) Decision {
	if p == nil || p.mode == "" {
		if p.Allows(info.Name) {
			return Allow
		}
		return Deny
	}
	if info.Capability == schema.CapabilityRead {
		return Allow
	}
	switch p.mode {
	case ModeReadOnly:
		return Deny
	case ModeApproval:
		return Ask
	case ModeAuto:
		if info.Capability == schema.CapabilityWrite || info.Capability == schema.CapabilityExecute {
			return Allow
		}
		return Ask
	default:
		return Deny
	}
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
