package adapter

import (
	"hino/components/tool"
	"hino/framework/runnable"
)

func AdaptTool(
	t tool.Tool,
) runnable.Runnable[string, string] {
	return runnable.RunnableFunc[string, string](t.Execute)
}
