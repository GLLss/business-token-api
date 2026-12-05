package api

import (
	"context"
	"net/http"

	"business-token-api/internal/logging"
)

func Shutdown(ctx context.Context, server *http.Server, logger *logging.Logger) error {
	logger.Info("api stopping", nil)
	if err := server.Shutdown(ctx); err != nil {
		return err
	}
	logger.Info("api stopped", nil)
	return nil
}
