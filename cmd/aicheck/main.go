// Command aicheck asks every provider in AI_PROVIDER_ORDER a made-up question
// that needs a tool. Run it before using a new key, model or provider. It needs
// AI_API_KEY and costs well under a cent.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/joho/godotenv"

	"arta-api/internal/ai"
	"arta-api/internal/config"
)

func main() {
	_ = godotenv.Load()
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if cfg.AI.Key == "" {
		fmt.Fprintln(os.Stderr, "AI_API_KEY is empty")
		os.Exit(1)
	}
	failed := false
	for _, provider := range cfg.AI.Providers {
		reply, err := ai.CheckProvider(context.Background(), cfg.AI, provider)
		if err != nil {
			failed = true
			fmt.Printf("FAIL  %-20s %v\n", provider, err)
			continue
		}
		fmt.Printf("ok    %-20s %s, %s, USD %.6f\n", provider, reply.Provider, reply.Model, reply.CostUSD)
	}
	if failed {
		os.Exit(1)
	}
}
