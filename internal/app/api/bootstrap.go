package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	appdb "business-token-api/db"
	"business-token-api/internal/accounting"
	"business-token-api/internal/commercial"
	"business-token-api/internal/config"
	"business-token-api/internal/gateway"
	"business-token-api/internal/governance"
	"business-token-api/internal/health"
	"business-token-api/internal/identity"
	"business-token-api/internal/logging"
	"business-token-api/internal/modelcatalog"
	"business-token-api/internal/observability"
	"business-token-api/internal/pricing"
	"business-token-api/internal/ratelimit"
	"business-token-api/internal/usage"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

const service = "api"

type Bootstrap struct {
	Config        *config.Config
	Logger        *logging.Logger
	Database      *sql.DB
	Relay         *gateway.Service
	Usage         *usage.Store
	Accounting    *accounting.Store
	Commercial    *commercial.Store
	Observability *observability.Store
	Governance    *governance.Store
	Catalog       *modelcatalog.Store
	Redis         *redis.Client
}

func NewBootstrap() *Bootstrap {
	cfg, err := config.Load()
	logger := logging.New(os.Stdout, "info")
	if err != nil {
		logger.Error("configuration load failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	logger = logging.New(os.Stdout, cfg.LogLevel)
	return &Bootstrap{Config: cfg, Logger: logger}
}

func (b *Bootstrap) Start() (*http.Server, error) {
	database, err := sql.Open("pgx", b.Config.PostgresURL)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	database.SetMaxOpenConns(20)
	database.SetMaxIdleConns(5)
	database.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := database.PingContext(ctx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := appdb.Migrate(ctx, database); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("migrate postgres: %w", err)
	}
	b.Database = database
	identityStore := identity.NewStore(database)
	b.Usage = usage.NewStore(database)
	b.Accounting = accounting.NewStore(identityStore, database)
	b.Commercial = commercial.NewStore(database)
	b.Observability = observability.NewStore(database)
	b.Governance = governance.NewStore(database)
	b.Catalog = modelcatalog.NewStore(database, b.Config.ChannelEncryptionKey)
	redisClient := redis.NewClient(&redis.Options{Addr: extractRedisAddress(b.Config.RedisURL)})
	b.Redis = redisClient
	gatewayStore := gateway.NewDBStore(database, redisClient, b.Config.ChannelEncryptionKey)
	priceStore := pricing.NewStore(database)
	b.Relay = gateway.NewServiceWithAdapters(gatewayStore,
		gateway.NewOpenAICompatibleAdapter(b.Config.UpstreamBaseURL, b.Config.UpstreamAPIKey, b.Config.UpstreamTimeout),
		gateway.NewAnthropicAdapter(b.Config.UpstreamBaseURL, b.Config.UpstreamAPIKey, b.Config.UpstreamTimeout),
		ratelimit.NewGatewayLimiter(redisClient), priceStore, b.Logger)
	b.Relay.Start()
	router := NewRouter(b.Config, b.Logger, identityStore, b.Usage, b.Accounting, b.Commercial, b.Observability, b.Governance, b.Catalog, b.Relay, gatewayStore, b.Config.InternalEventsToken, health.Check)
	server := &http.Server{
		Addr:              ":" + itoa(b.Config.HTTPPort),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	b.Logger.Info("api started", map[string]any{"service": service, "port": b.Config.HTTPPort, "env": b.Config.Environment})
	return server, nil
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

func extractRedisAddress(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	return parsed.Host
}
