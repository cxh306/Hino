package schema

import (
	"context"
	"fmt"
	"github.com/nikolalohinski/gonja"
	"github.com/nikolalohinski/gonja/config"
	"github.com/nikolalohinski/gonja/exec"
	"github.com/nikolalohinski/gonja/nodes"
	"github.com/nikolalohinski/gonja/parser"
	"github.com/slongfield/pyfmt"
	"strings"
	"sync"
	"text/template"
)

type FormatType uint8

const (
	FString FormatType = iota
	GoTemplate
	Jinja2
)

type MessagesTemplate interface {
	Format(context.Context, map[string]any, FormatType) ([]*Message, error)
}
type messagesPlaceholder struct {
	key      string
	optional bool
}

func MessagesPlaceholder(key string, optional bool) MessagesTemplate {
	return &messagesPlaceholder{key, optional}
}
func (p *messagesPlaceholder) Format(_ context.Context, vs map[string]any, _ FormatType) ([]*Message, error) {
	v, ok := vs[p.key]
	if !ok {
		if p.optional {
			return []*Message{}, nil
		}
		return nil, fmt.Errorf("missing messages: %s", p.key)
	}
	msgs, ok := v.([]*Message)
	if !ok {
		return nil, fmt.Errorf("placeholder %q requires []*Message, got %T", p.key, v)
	}
	return msgs, nil
}
func (m *Message) Format(_ context.Context, vs map[string]any, kind FormatType) ([]*Message, error) {
	if m == nil {
		return nil, fmt.Errorf("nil message template")
	}
	c, err := formatContent(m.Content, vs, kind)
	if err != nil {
		return nil, err
	}
	copied := *m
	copied.Content = c
	return []*Message{&copied}, nil
}
func formatContent(content string, vs map[string]any, kind FormatType) (string, error) {
	switch kind {
	case FString:
		return pyfmt.Fmt(content, vs)
	case GoTemplate:
		t, err := template.New("message").Option("missingkey=error").Parse(content)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		if err = t.Execute(&b, vs); err != nil {
			return "", err
		}
		return b.String(), nil
	case Jinja2:
		env, err := getJinjaEnv()
		if err != nil {
			return "", err
		}
		t, err := env.FromString(content)
		if err != nil {
			return "", err
		}
		return t.Execute(vs)
	default:
		return "", fmt.Errorf("unknown format type: %v", kind)
	}
}

var jinjaOnce sync.Once
var jinjaEnv *gonja.Environment
var jinjaErr error

func getJinjaEnv() (*gonja.Environment, error) {
	jinjaOnce.Do(func() {
		jinjaEnv = gonja.NewEnvironment(config.DefaultConfig, gonja.DefaultLoader)
		for _, name := range []string{"include", "extends", "from", "import"} {
			if jinjaEnv.Statements.Exists(name) {
				if err := jinjaEnv.Statements.Replace(name, func(_, _ *parser.Parser) (nodes.Statement, error) {
					return nil, fmt.Errorf("template file access disabled: %s", name)
				}); err != nil {
					jinjaErr = err
					return
				}
			}
		}
		for _, name := range []string{"file", "fileset"} {
			if jinjaEnv.Filters.Exists(name) {
				if err := jinjaEnv.Filters.Replace(name, func(_ *exec.Evaluator, _ *exec.Value, _ *exec.VarArgs) *exec.Value {
					return exec.AsValue(fmt.Errorf("template file access disabled: %s", name))
				}); err != nil {
					jinjaErr = err
					return
				}
			}
		}
	})
	return jinjaEnv, jinjaErr
}
