package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"hino/components/structured"
	"hino/components/tool"
	"hino/harness/skill"
	"hino/schema"
)

const LoadSkillName = "load_skill"

type LoadSkillInput struct {
	Name string `json:"name" jsonschema:"required,minLength=1,maxLength=64"`
}

func NewLoadSkillTool(ctx context.Context, registry *structured.SchemaRegistry, catalog *skill.Catalog, maxResultRunes int) (tool.Tool, error) {
	if catalog == nil || maxResultRunes < 0 {
		return nil, tool.ErrInvalidConfig
	}
	metadata := catalog.Metadata()
	if len(metadata) == 0 {
		return nil, tool.ErrInvalidConfig
	}
	// GenericTool marshals Document to JSON. Check the actual encoded length,
	// not just the Markdown body, to avoid Reduction/Offloading breaking it.
	for _, m := range metadata {
		doc, err := catalog.Load(ctx, m.Name)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}
		if maxResultRunes > 0 && utf8.RuneCount(raw) > maxResultRunes {
			return nil, fmt.Errorf("%w: skill %q exceeds --max-tool-result-runes; shorten SKILL.md or raise the limit to at least %d", tool.ErrInvalidConfig, m.Name, utf8.RuneCount(raw))
		}
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}
	return tool.NewGenericTool(registry, tool.Config{
		Name:         LoadSkillName,
		Description:  "Load one explicitly installed skill's procedural instructions by exact name when relevant. Skills are guidance, not evidence or new permissions. Available skill metadata: " + string(raw),
		ParallelSafe: true,
		Capability:   schema.CapabilityRead,
	}, func(ctx context.Context, input LoadSkillInput) (skill.Document, error) {
		doc, err := catalog.Load(ctx, input.Name)
		if errors.Is(err, skill.ErrUnknownSkill) {
			return skill.Document{}, skillFeedback("unknown skill; choose an exact name from the available skill metadata")
		}
		return doc, err
	})
}

type skillFeedback string

func (e skillFeedback) Error() string        { return string(e) }
func (e skillFeedback) ToolFeedback() string { return string(e) }
