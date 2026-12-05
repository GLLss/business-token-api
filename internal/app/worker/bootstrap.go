package worker

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"time"

	"business-token-api/internal/accounting"
	"business-token-api/internal/commercial"
	"business-token-api/internal/config"
	"business-token-api/internal/gateway"
	"business-token-api/internal/governance"
	"business-token-api/internal/identity"
	"business-token-api/internal/logging"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

const service = "worker"

type Bootstrap struct {
	Config     *config.Config
	Logger     *logging.Logger
	Database   *sql.DB
	Accounting *accounting.Store
	Commercial *commercial.Store
	Governance *governance.Store
	Gateway    *gateway.DBStore
	Redis      redis.UniversalClient
}

type Runner struct {
	ctx             context.Context
	cancel          context.CancelFunc
	ticker          *time.Ticker
	reconcileTicker *time.Ticker
	logger          *logging.Logger
	done            chan struct{}
	accounting      *accounting.Store
	commercial      *commercial.Store
	governance      *governance.Store
	gateway         *gateway.DBStore
}

func NewBootstrap() *Bootstrap {
	cfg, err := config.Load()
	logger := logging.New(os.Stdout, "info")
	if err != nil {
		logger.Error("configuration load failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	return &Bootstrap{Config: cfg, Logger: logging.New(os.Stdout, cfg.LogLevel)}
}

func extractRedisAddress(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	return parsed.Host
}

func (b *Bootstrap) Start(ctx context.Context) *Runner {
	database, err := sql.Open("pgx", b.Config.PostgresURL)
	if err != nil {
		b.Logger.Error("worker open postgres failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
	defer cancelPing()
	if err := database.PingContext(pingCtx); err != nil {
		_ = database.Close()
		b.Logger.Error("worker ping postgres failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	b.Database = database
	b.Accounting = accounting.NewStore(identity.NewStore(database), database)
	b.Commercial = commercial.NewStore(database)
	b.Governance = governance.NewStore(database)
	redisClient := redis.NewClient(&redis.Options{Addr: extractRedisAddress(b.Config.RedisURL)})
	b.Redis = redisClient
	b.Gateway = gateway.NewDBStore(database, redisClient, b.Config.ChannelEncryptionKey)
	runnerCtx, cancel := context.WithCancel(ctx)
	runner := &Runner{
		ctx:             runnerCtx,
		cancel:          cancel,
		ticker:          time.NewTicker(b.Config.WorkerInterval),
		reconcileTicker: time.NewTicker(b.Config.ReconcileInterval),
		logger:          b.Logger,
		done:            make(chan struct{}),
		accounting:      b.Accounting,
		commercial:      b.Commercial,
		governance:      b.Governance,
		gateway:         b.Gateway,
	}
	go runner.run()
	b.Logger.Info("worker started", map[string]any{"service": service, "interval": b.Config.WorkerInterval.String(), "reconcile_interval": b.Config.ReconcileInterval.String()})
	return runner
}
