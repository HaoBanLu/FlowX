package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"flowx/backend/internal/controlapi/business"
	"flowx/backend/internal/controlapi/conversion"
	"flowx/backend/internal/controlapi/report"
	"flowx/backend/pkg/platform/config"
	"flowx/backend/pkg/platform/database"
	"flowx/backend/pkg/platform/httpserver"
	"github.com/gin-gonic/gin"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		client := http.Client{Timeout: 2 * time.Second}
		response, err := client.Get("http://127.0.0.1:8080/health/ready")
		if err != nil || response.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		response.Body.Close()
		return
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg, err := config.Load("control-api")
	if err != nil {
		slog.Error("configuration invalid", "error", err)
		os.Exit(1)
	}
	db, err := database.OpenPostgres(context.Background(), cfg.PostgresDSN)
	if err != nil {
		slog.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	authService := auth.New(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTExpiry)
	authHandler := auth.NewHandler(authService)
	businessHandler := business.New(db, authService)
	defer businessHandler.Close()
	conversionHandler, err := conversion.New(db)
	if err != nil {
		slog.Error("conversion service unavailable", "error", err)
		os.Exit(1)
	}
	defer conversionHandler.Close()
	reportHandler, err := report.New(db)
	if err != nil {
		slog.Error("report service unavailable", "error", err)
		os.Exit(1)
	}
	defer reportHandler.Close()
	if err := httpserver.Run(httpserver.Config{Name: "control-api", Addr: cfg.HTTPAddr}, func(r *gin.Engine) {
		r.GET("/api/v1/system/info", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"code": "OK", "data": gin.H{"service": "control-api"}})
		})
		authHandler.Register(r.Group("/api/v1"))
		conversionHandler.RegisterPublic(r.Group("/api/v1"))
		businessGroup := r.Group("/api/v1", authHandler.Middleware(), auth.RateLimit(600, time.Minute), authHandler.RequireRoles("admin", "operator"))
		businessHandler.Register(businessGroup)
		conversionHandler.RegisterAdmin(businessGroup)
		reportGroup := r.Group("/api/v1", authHandler.Middleware(), auth.RateLimit(600, time.Minute), authHandler.RequireRoles("admin", "operator", "finance", "channel"))
		businessHandler.RegisterRead(reportGroup)
		conversionHandler.RegisterRead(reportGroup)
		reportHandler.Register(reportGroup)
	}); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
