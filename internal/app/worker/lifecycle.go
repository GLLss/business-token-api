package worker

import (
	"context"

	"business-token-api/internal/logging"
)

func Shutdown(ctx context.Context, runner *Runner, logger *logging.Logger) error {
	logger.Info("worker stopping", nil)
	runner.cancel()
	select {
	case <-runner.done:
		logger.Info("worker stopped", nil)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
