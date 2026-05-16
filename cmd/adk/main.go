// Command adk boots the same orchestrator agent through Google ADK's
// universal launcher, enabling `go run ./cmd/adk` (console REPL) and
// `go run ./cmd/adk web webui api` (dev WebUI + REST API on :8080).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/AmandaIsrael/public-apis-agent/internal/config"
	agentpkg "github.com/AmandaIsrael/public-apis-agent/internal/usecase/agent"
	"github.com/AmandaIsrael/public-apis-agent/internal/usecase/apiregistry"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/genai"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}

	ctx := context.Background()

	reg, err := apiregistry.Load(cfg.RegistryPath)
	if err != nil {
		return err
	}

	llm, err := gemini.NewModel(ctx, cfg.GeminiModel, &genai.ClientConfig{
		APIKey: cfg.GoogleAPIKey,
	})
	if err != nil {
		return err
	}

	rootAgent, err := agentpkg.LoadRootAgent(ctx, llm, reg, cfg.FetchTimeout)
	if err != nil {
		return err
	}

	launcherConfig := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(rootAgent),
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, launcherConfig, os.Args[1:]); err != nil {
		return fmt.Errorf("launcher (expected syntax: %s): %w", l.CommandLineSyntax(), err)
	}
	return nil
}
