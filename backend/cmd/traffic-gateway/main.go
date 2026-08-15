package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"

	"flowx/backend/internal/gateway"
	"flowx/backend/pkg/platform/httpserver"
	"github.com/gin-gonic/gin"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	svc, err := gateway.New(ctx)
	if err != nil {
		slog.Error("gateway initialization failed", "error", err)
		os.Exit(1)
	}
	defer svc.Close()
	if err := httpserver.Run(httpserver.Config{Name: "traffic-gateway", Addr: ":8080"}, func(r *gin.Engine) {
		svc.Register(r)
	}); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
