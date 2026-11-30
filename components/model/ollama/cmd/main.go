package main

import (
	"context"
	"fmt"
	"log"

	"hino/components/model/ollama"
	"hino/schema"
)

func main() {
	m, err := ollama.NewOllamaModel(ollama.Config{
		Model: "qwen3:8b",
	})
	if err != nil {
		log.Fatal(err)
	}

	response, err := m.Generate(
		context.Background(),
		schema.GenerateRequest{
			History: []schema.Message{
				schema.SystemMessage("你是一个Go开发助手"),
				schema.UserMessage("什么是Agent Harness？"),
			},
			MaxOutputTokens: 1024,
			Temperature:     0.2,
		},
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Answer:", response.Message.Content)
	fmt.Println("Finish:", response.FinishReason)
	fmt.Println("Usage:", response.Usage)
}
