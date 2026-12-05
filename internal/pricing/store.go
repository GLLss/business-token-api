package pricing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

var ErrPriceUnavailable = errors.New("model price unavailable")

func (s *Store) Price(ctx context.Context, model string, priceVersionID int64) (Price, error) {
	p := Price{Model: model, Version: "model-price-v1"}
	var updatedAt time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT id,input_micro_credits_per_million,output_micro_credits_per_million,
		       cache_read_micro_credits_per_million,cache_write_micro_credits_per_million,
		       tool_micro_credits_per_million,updated_at
		FROM model_price_versions
		WHERE model=$1 AND status='active' AND ($2=0 OR id=$2)`, model, priceVersionID).
		Scan(&p.ID, &p.InputMicroPerMillion, &p.OutputMicroPerMillion, &p.CacheReadMicroPerMillion,
			&p.CacheWriteMicroPerMillion, &p.ToolMicroPerMillion, &updatedAt)
	if err != nil {
		return Price{}, fmt.Errorf("%w: %v", ErrPriceUnavailable, err)
	}
	p.Version = fmt.Sprintf("model:%s:v%d", model, p.ID)
	return p, nil
}

func (s *Store) Ratios(ctx context.Context, orgID int64, model, planSelector, seatSelector, scene string) ([]Ratio, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT version,scope_type,selector,ratio_micro
		FROM ratio_versions
		WHERE status='active' AND effective_at<=now() AND (expires_at IS NULL OR expires_at>now())
		  AND (org_id IS NULL OR org_id=$1)
		  AND ((scope_type='global' AND selector='*')
		    OR (scope_type='model' AND selector=$2)
		    OR (scope_type='org' AND org_id=$1)
		    OR (scope_type='plan' AND selector=$3)
		    OR (scope_type='seat' AND selector=$4)
		    OR (scope_type='scene' AND selector=$5))
		ORDER BY CASE scope_type WHEN 'global' THEN 1 WHEN 'model' THEN 2 WHEN 'org' THEN 3
		                      WHEN 'plan' THEN 4 WHEN 'seat' THEN 5 WHEN 'scene' THEN 6 ELSE 7 END`, orgID, model, planSelector, seatSelector, scene)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ratios := []Ratio{}
	for rows.Next() {
		item := Ratio{}
		if err := rows.Scan(&item.Version, &item.Scope, &item.Selector, &item.RatioMicro); err != nil {
			return nil, err
		}
		ratios = append(ratios, item)
	}
	return ratios, rows.Err()
}

type TestStore struct{}

func NewTestStore() TestStore { return TestStore{} }

func (s TestStore) Price(_ context.Context, _ string, _ int64) (Price, error) {
	return Price{Version: "test-v1", InputMicroPerMillion: 1_000_000, OutputMicroPerMillion: 1_000_000}, nil
}

func (s TestStore) Ratios(context.Context, int64, string, string, string, string) ([]Ratio, error) {
	return nil, nil
}
