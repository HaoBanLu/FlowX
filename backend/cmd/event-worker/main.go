package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"

	"flowx/backend/internal/eventworker"
	"flowx/backend/pkg/platform/httpserver"
	"github.com/gin-gonic/gin"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	worker, err := eventworker.New(ctx)
	if err != nil {
		slog.Error("worker initialization failed", "error", err)
		os.Exit(1)
	}
	defer worker.Close()
	go func() {
		if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("worker stopped", "error", err)
		}
	}()
	if err := httpserver.Run(httpserver.Config{Name: "event-worker", Addr: ":8080"}, func(_ *gin.Engine) {}); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
