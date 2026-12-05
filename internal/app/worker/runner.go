package worker

import (
	"context"
	"time"
)

const workerBatchSize = 100

func (r *Runner) run() {
	defer close(r.done)
	for {
		select {
		case <-r.ctx.Done():
			r.reconcileTicker.Stop()
			return
		case <-r.ticker.C:
			ctx, cancel := context.WithTimeout(r.ctx, 10*time.Second)
			count, err := r.accounting.ProcessOutbox(ctx, workerBatchSize)
			if err != nil {
				r.logger.Error("usage outbox processing failed", map[string]any{"error": err.Error()})
			}
			expired, err := r.accounting.ExpireReservations(ctx)
			if err != nil {
				r.logger.Error("reservation expiry failed", map[string]any{"error": err.Error()})
			}
			if _, err := r.commercial.ResetPeriods(ctx); err != nil {
				r.logger.Error("commercial period reset failed", map[string]any{"error": err.Error()})
			}
			outbox, outboxErr := r.gateway.PendingOutbox(ctx, workerBatchSize)
			published := 0
			if outboxErr == nil {
				for _, event := range outbox {
					// Local deterministic outbox dispatch. Kafka deployment publishes from this boundary.
					if err := r.gateway.MarkOutboxPublished(ctx, event.EventID); err == nil {
						published++
					}
				}
			} else {
				r.logger.Error("canonical outbox scan failed", map[string]any{"error": outboxErr.Error()})
			}
			gatewayExpired, gatewayExpiredErr := r.gateway.ExpireReservations(ctx, workerBatchSize)
			if gatewayExpiredErr != nil {
				r.logger.Error("gateway reservation expiry failed", map[string]any{"error": gatewayExpiredErr.Error()})
			}
			alerts, alertErr := r.governance.EvaluateAlerts(ctx)
			if alertErr != nil {
				r.logger.Error("alert evaluation failed", map[string]any{"error": alertErr.Error()})
			}
			cancel()
			r.logger.Info("usage worker processed", map[string]any{"settled": count, "expired": expired, "gateway_expired": gatewayExpired, "outbox_published": published, "alerts": alerts})
		case <-r.reconcileTicker.C:
			ctx, cancel := context.WithTimeout(r.ctx, 2*time.Minute)
			until := time.Now().UTC()
			run, err := r.governance.CreateReconciliationRun(ctx, until.Add(-time.Hour), until)
			if err != nil {
				r.logger.Error("reconciliation run failed", map[string]any{"error": err.Error()})
			} else {
				r.logger.Info("reconciliation completed", map[string]any{"run_id": run.ID, "differences": run.DifferenceCount})
			}
			cancel()
		}
	}
}
