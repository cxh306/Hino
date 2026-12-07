package mcp

import (
	"fmt"
	"regexp"
	"strings"
)

// Keep names compatible with Hino's 64-character Tool Registry after mcp_ prefix.
var supportedName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,60}$`)

func ParseToolNames(raw string) ([]string, error) {
	var names []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if !supportedName.MatchString(name) {
			return nil, fmt.Errorf("unsupported MCP tool name %q", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate MCP tool name %q", name)
		}
		seen[name] = true
		names = append(names, name)
		if len(names) > 32 {
			return nil, fmt.Errorf("at most 32 MCP tools may be selected")
		}
	}
	return names, nil
}
