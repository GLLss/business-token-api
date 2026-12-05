package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/accounting"
	"business-token-api/internal/commercial"
	"business-token-api/internal/config"
	"business-token-api/internal/gateway"
	"business-token-api/internal/governance"
	"business-token-api/internal/health"
	"business-token-api/internal/httpapi/middleware"
	"business-token-api/internal/identity"
	"business-token-api/internal/logging"
	"business-token-api/internal/modelcatalog"
	"business-token-api/internal/observability"
	"business-token-api/internal/usage"
)

var version = "0.1.0"

var processStartedAt = time.Now().UTC()

func NewRouter(cfg *config.Config, logger *logging.Logger, store *identity.Store, usageStore *usage.Store, accountingStore *accounting.Store, commercialStore *commercial.Store, observabilityStore *observability.Store, governanceStore *governance.Store, catalogStore *modelcatalog.Store, relayService *gateway.Service, gatewayStore *gateway.DBStore, internalToken string, checker func(context.Context, string, string, map[string]health.Probe) health.Report) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), middleware.RequestID(), middleware.Logger(logger))

	probes := map[string]health.Probe{
		"postgres": health.TCPProbe(extractHostPort(cfg.PostgresURL)),
		"redis":    health.TCPProbe(extractHostPort(cfg.RedisURL)),
		"mq":       health.TCPProbe(extractHostPort(cfg.MQURL)),
	}

	router.GET("/internal/health", func(c *gin.Context) {
		report := checker(c.Request.Context(), cfg.Environment, version, probes)
		status := http.StatusOK
		if report.Status != health.StatusPass {
			status = http.StatusServiceUnavailable
		}
		report.Process = health.Process{
			Service:   "api",
			PID:       os.Getpid(),
			StartedAt: processStartedAt.Format(time.RFC3339),
		}
		report.ConfigFingerprint = configFingerprint(cfg)
		c.JSON(status, report)
	})

	router.GET("/internal/ready", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "pass"})
	})

	registerAPIRoutes(router, store, usageStore, accountingStore, commercialStore, observabilityStore, governanceStore, catalogStore, relayService)
	registerRelayRoutes(router, relayService)
	registerInternalRoutes(router, gatewayStore, internalToken)

	return router
}

func extractHostPort(raw string) string {
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return strings.TrimSuffix(raw, "/")
}

func configFingerprint(cfg *config.Config) string {
	value := fmt.Sprintf("%s|%s|%s|%s", cfg.Environment, cfg.PostgresURL, cfg.RedisURL, cfg.MQURL)
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:16]
}
