package modelcatalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"business-token-api/internal/pricing"
)

func coeffFromMicro(micro int64) float64 { return pricing.CoeffFromMicro(micro) }

var (
	ErrNotFound  = errors.New("model catalog item not found")
	ErrInvalid   = errors.New("model catalog item is invalid")
	ErrDuplicate = errors.New("model catalog item already exists")
)

type Store struct {
	db            *sql.DB
	encryptionKey string
}

func NewStore(db *sql.DB, encryptionKey string) *Store {
	return &Store{db: db, encryptionKey: encryptionKey}
}

func (s *Store) ListModels(ctx context.Context) ([]Model, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id,m.name,m.display_name,array_to_string(m.protocols,','),m.status,m.created_at,m.updated_at,
		       COUNT(DISTINCT b.id),
		       p.id,p.version_no,p.input_price_micro_yuan_per_million,p.output_price_micro_yuan_per_million,
		       p.cache_read_price_micro_yuan_per_million,p.cache_write_price_micro_yuan_per_million,
		       p.input_credit_coeff_micro,p.cached_input_credit_coeff_micro,p.output_credit_coeff_micro,
		       p.status,p.reason,p.effective_at,p.created_at,p.published_at
		FROM models m
		LEFT JOIN model_channel_bindings b ON b.model_id=m.id
		LEFT JOIN model_price_versions p ON p.model=m.name AND p.status='active'
		GROUP BY m.id,p.id
		ORDER BY m.status DESC,m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	models, err := scanModels(rows)
	if err != nil {
		return nil, err
	}
	for i := range models {
		bindings, bindErr := s.ListBindings(ctx, models[i].ID)
		if bindErr != nil {
			return nil, bindErr
		}
		models[i].Bindings = bindings
	}
	return models, rows.Err()
}

func (s *Store) GetModel(ctx context.Context, modelID string) (Model, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT m.id,m.name,m.display_name,array_to_string(m.protocols,','),m.status,m.created_at,m.updated_at,
		       COUNT(DISTINCT b.id),
		       p.id,p.version_no,p.input_price_micro_yuan_per_million,p.output_price_micro_yuan_per_million,
		       p.cache_read_price_micro_yuan_per_million,p.cache_write_price_micro_yuan_per_million,
		       p.input_credit_coeff_micro,p.cached_input_credit_coeff_micro,p.output_credit_coeff_micro,
		       p.status,p.reason,p.effective_at,p.created_at,p.published_at
		FROM models m
		LEFT JOIN model_channel_bindings b ON b.model_id=m.id
		LEFT JOIN model_price_versions p ON p.model=m.name AND p.status='active'
		WHERE m.name=$1
		GROUP BY m.id,p.id`, modelID)
	models, err := scanModelsRows(row)
	if err != nil {
		return Model{}, ErrNotFound
	}
	model := models[0]
	bindings, err := s.ListBindings(ctx, model.ID)
	if err != nil {
		return Model{}, err
	}
	model.Bindings = bindings
	return model, nil
}

func scanModels(rows *sql.Rows) ([]Model, error) {
	result := []Model{}
	for rows.Next() {
		item, err := scanModel(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func scanModelsRows(row *sql.Row) ([]Model, error) {
	item := Model{}
	if err := scanModelValues(row, &item); err != nil {
		return nil, err
	}
	return []Model{item}, nil
}

type scanner interface{ Scan(dest ...any) error }

func scanModel(row scanner) (Model, error) {
	item := Model{}
	err := scanModelValues(row, &item)
	return item, err
}

func scanModelValues(row scanner, item *Model) error {
	var protocols string
	var activePriceID, versionNo, input, output, cacheRead, cacheWrite sql.NullInt64
	var inputCoeff, cachedCoeff, outputCoeff sql.NullInt64
	var priceStatus, reason sql.NullString
	var effectiveAt, priceCreated sql.NullTime
	var publishedAt sql.NullTime
	if err := row.Scan(&item.ID, &item.ModelID, &item.DisplayName, &protocols, &item.Status,
		&item.CreatedAt, &item.UpdatedAt, &item.BindingCount,
		&activePriceID, &versionNo, &input, &output, &cacheRead, &cacheWrite,
		&inputCoeff, &cachedCoeff, &outputCoeff,
		&priceStatus, &reason, &effectiveAt, &priceCreated, &publishedAt); err != nil {
		return err
	}
	item.Protocols = parseProtocols(protocols)
	if activePriceID.Valid {
		item.ActivePrice = &Price{
			ID: activePriceID.Int64, ModelID: item.ModelID, VersionNo: versionNo.Int64,
			InputPriceMicroYuanPerMillion: input.Int64, OutputPriceMicroYuanPerMillion: output.Int64,
			CacheReadPriceMicroYuanPerMillion: cacheRead.Int64, CacheWritePriceMicroYuanPerMillion: cacheWrite.Int64,
			InputCreditCoeff: coeffFromMicro(inputCoeff.Int64), CachedInputCreditCoeff: coeffFromMicro(cachedCoeff.Int64),
			OutputCreditCoeff: coeffFromMicro(outputCoeff.Int64),
			Status:            priceStatus.String, Reason: reason.String,
			EffectiveAt: effectiveAt.Time, CreatedAt: priceCreated.Time,
		}
		if publishedAt.Valid {
			published := publishedAt.Time
			item.ActivePrice.PublishedAt = &published
		}
	}
	return nil
}

func parseProtocols(value any) []string {
	text, _ := value.(string)
	if text == "" {
		return []string{}
	}
	return strings.Split(text, ",")
}

func (s *Store) CreateModel(ctx context.Context, input CreateModelInput) (Model, error) {
	if strings.TrimSpace(input.ModelID) == "" || !ValidateProtocols(input.Protocols) {
		return Model{}, ErrInvalid
	}
	status := input.Status
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		return Model{}, ErrInvalid
	}
	display := input.DisplayName
	if display == "" {
		display = input.ModelID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Model{}, err
	}
	defer tx.Rollback()
	var id int64
	protocols := strings.Join(input.Protocols, ",")
	err = tx.QueryRowContext(ctx, `
		INSERT INTO models(name,display_name,protocols,status) VALUES($1,$2,string_to_array($3,','),$4)
		RETURNING id`, input.ModelID, display, protocols, status).Scan(&id)
	if err != nil {
		return Model{}, mapError(err)
	}
	for _, binding := range input.Bindings {
		if _, err := createBindingTx(ctx, tx, id, input.Protocols, binding); err != nil {
			return Model{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Model{}, err
	}
	return s.GetModel(ctx, input.ModelID)
}

func (s *Store) UpdateModel(ctx context.Context, modelID string, input UpdateModelInput) (Model, error) {
	model, err := s.GetModel(ctx, modelID)
	if err != nil {
		return Model{}, err
	}
	if input.Protocols != nil && !ValidateProtocols(*input.Protocols) {
		return Model{}, ErrInvalid
	}
	// A model may not advertise less capability than its live bindings actually provide.
	if input.Protocols != nil {
		for _, binding := range model.Bindings {
			if binding.Status != "active" {
				continue
			}
			for _, protocol := range binding.Protocols {
				if !contains(*input.Protocols, protocol) {
					return Model{}, ErrInvalid
				}
			}
		}
	}
	query := `UPDATE models SET updated_at=now()`
	args := []any{}
	if input.DisplayName != nil {
		args = append(args, *input.DisplayName)
		query += fmt.Sprintf(",display_name=$%d", len(args))
	}
	if input.Protocols != nil {
		args = append(args, strings.Join(*input.Protocols, ","))
		query += fmt.Sprintf(",protocols=string_to_array($%d,',')", len(args))
	}
	if input.Status != nil {
		if *input.Status != "active" && *input.Status != "disabled" {
			return Model{}, ErrInvalid
		}
		args = append(args, *input.Status)
		query += fmt.Sprintf(",status=$%d", len(args))
	}
	if len(args) == 0 {
		return model, nil
	}
	args = append(args, modelID)
	query += fmt.Sprintf(" WHERE name=$%d", len(args))
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return Model{}, err
	}
	return s.GetModel(ctx, modelID)
}

func (s *Store) ListChannels(ctx context.Context) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,name,code,base_url,api_key_last4,status,region,p95_latency_ms,error_rate,created_at,updated_at
		FROM channels ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Channel{}
	for rows.Next() {
		item := Channel{}
		if err := rows.Scan(&item.ID, &item.Name, &item.Code, &item.BaseURL, &item.APIKeyLast4, &item.Status,
			&item.Region, &item.P95LatencyMS, &item.ErrorRate,
			&item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateChannel(ctx context.Context, input CreateChannelInput) (Channel, error) {
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.BaseURL) == "" {
		return Channel{}, ErrInvalid
	}
	status := input.Status
	if status == "" {
		status = "active"
	}
	region := input.Region
	if region == "" {
		region = "global"
	}
	if status != "active" && status != "disabled" {
		return Channel{}, ErrInvalid
	}
	if input.APIKey == "" {
		return Channel{}, ErrInvalid
	}
	encrypted, err := EncryptAPIKey(input.APIKey, s.encryptionKey)
	if err != nil {
		return Channel{}, err
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO channels(name,code,base_url,api_key,api_key_last4,api_key_encoding,status,region)
		VALUES($1,$2,$3,$4,$5,'gcm-v1',$6,$7) RETURNING id`,
		input.Name, input.Code, input.BaseURL, encrypted, APIKeyLast4(input.APIKey), status, region).Scan(&id)
	if err != nil {
		return Channel{}, mapError(err)
	}
	return s.getChannel(ctx, id)
}

func (s *Store) UpdateChannel(ctx context.Context, id int64, input UpdateChannelInput) (Channel, error) {
	query := `UPDATE channels SET updated_at=now()`
	args := []any{}
	if input.Name != nil {
		args = append(args, *input.Name)
		query += fmt.Sprintf(",name=$%d", len(args))
	}
	if input.BaseURL != nil {
		args = append(args, *input.BaseURL)
		query += fmt.Sprintf(",base_url=$%d", len(args))
	}
	if input.Status != nil {
		if *input.Status != "active" && *input.Status != "disabled" {
			return Channel{}, ErrInvalid
		}
		args = append(args, *input.Status)
		query += fmt.Sprintf(",status=$%d", len(args))
	}
	if input.Region != nil {
		args = append(args, *input.Region)
		query += fmt.Sprintf(",region=$%d", len(args))
	}
	if input.APIKey != nil {
		if *input.APIKey == "" {
			return Channel{}, ErrInvalid
		}
		encrypted, err := EncryptAPIKey(*input.APIKey, s.encryptionKey)
		if err != nil {
			return Channel{}, err
		}
		args = append(args, encrypted, APIKeyLast4(*input.APIKey))
		query += fmt.Sprintf(",api_key=$%d,api_key_last4=$%d,api_key_encoding='gcm-v1'", len(args)-1, len(args))
	}
	if len(args) == 0 {
		return s.getChannel(ctx, id)
	}
	args = append(args, id)
	query += fmt.Sprintf(" WHERE id=$%d", len(args))
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return Channel{}, err
	}
	return s.getChannel(ctx, id)
}

func (s *Store) getChannel(ctx context.Context, id int64) (Channel, error) {
	item := Channel{}
	err := s.db.QueryRowContext(ctx, `
		SELECT id,name,code,base_url,api_key_last4,status,region,p95_latency_ms,error_rate,created_at,updated_at
		FROM channels WHERE id=$1`, id).
		Scan(&item.ID, &item.Name, &item.Code, &item.BaseURL, &item.APIKeyLast4, &item.Status,
			&item.Region, &item.P95LatencyMS, &item.ErrorRate, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	return item, err
}

func (s *Store) ListBindings(ctx context.Context, modelID int64) ([]Binding, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id,b.model_id,m.name,b.channel_id,c.name,b.upstream_model_id,array_to_string(b.protocols,','),
		       b.ratio_micro,b.priority,b.weight,b.status,b.created_at,b.updated_at
		FROM model_channel_bindings b
		JOIN models m ON m.id=b.model_id
		JOIN channels c ON c.id=b.channel_id
		WHERE b.model_id=$1 ORDER BY b.priority,c.name`, modelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Binding{}
	for rows.Next() {
		item := Binding{}
		protocols := ""
		if err := rows.Scan(&item.ID, &item.ModelID, &item.ModelCode, &item.ChannelID, &item.ChannelName, &item.UpstreamModelID,
			&protocols, &item.RatioMicro, &item.Priority, &item.Weight, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Protocols = parseProtocols(protocols)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateBinding(ctx context.Context, modelID string, input CreateBindingInput) (Binding, error) {
	model, err := s.GetModel(ctx, modelID)
	if err != nil {
		return Binding{}, err
	}
	if !ValidateProtocols(input.Protocols) || !protocolsSubset(input.Protocols, model.Protocols) {
		return Binding{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Binding{}, err
	}
	defer tx.Rollback()
	bindingID, err := createBindingTx(ctx, tx, model.ID, model.Protocols, input)
	if err != nil {
		return Binding{}, err
	}
	if err := tx.Commit(); err != nil {
		return Binding{}, mapError(err)
	}
	return s.getBinding(ctx, bindingID)
}

func createBindingTx(ctx context.Context, tx *sql.Tx, modelID int64, allowed []string, input CreateBindingInput) (int64, error) {
	if !ValidateProtocols(input.Protocols) || !protocolsSubset(input.Protocols, allowed) || input.UpstreamModelID == "" || input.ChannelID == 0 {
		return 0, ErrInvalid
	}
	ratio := input.RatioMicro
	if ratio == 0 {
		ratio = 1000000
	}
	priority := input.Priority
	if priority == 0 {
		priority = 100
	}
	weight := input.Weight
	if weight == 0 {
		weight = 100
	}
	status := input.Status
	if status == "" {
		status = "active"
	}
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM channels WHERE id=$1`, input.ChannelID).Scan(&count); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, ErrNotFound
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO model_channel_bindings(model_id,channel_id,upstream_model_id,protocols,ratio_micro,priority,weight,status)
		VALUES($1,$2,$3,string_to_array($4,','),$5,$6,$7,$8) RETURNING id`,
		modelID, input.ChannelID, input.UpstreamModelID, strings.Join(input.Protocols, ","), ratio, priority, weight, status).Scan(&id)
	if err != nil {
		return 0, mapError(err)
	}
	return id, nil
}

func (s *Store) UpdateBinding(ctx context.Context, id int64, input UpdateBindingInput) (Binding, error) {
	current, err := s.getBinding(ctx, id)
	if err != nil {
		return Binding{}, err
	}
	model, err := s.GetModel(ctx, fmt.Sprint(current.ModelID))
	if err != nil {
		// Bindings store numeric model IDs; GetModel expects the public ID, so load it directly.
		var publicID string
		if lookupErr := s.db.QueryRowContext(ctx, `SELECT name FROM models WHERE id=$1`, current.ModelID).Scan(&publicID); lookupErr != nil {
			return Binding{}, lookupErr
		}
		model, err = s.GetModel(ctx, publicID)
		if err != nil {
			return Binding{}, err
		}
	}
	if input.Protocols != nil && (!ValidateProtocols(*input.Protocols) || !protocolsSubset(*input.Protocols, model.Protocols)) {
		return Binding{}, ErrInvalid
	}
	query := `UPDATE model_channel_bindings SET updated_at=now()`
	args := []any{}
	if input.UpstreamModelID != nil {
		args = append(args, *input.UpstreamModelID)
		query += fmt.Sprintf(",upstream_model_id=$%d", len(args))
	}
	if input.Protocols != nil {
		args = append(args, strings.Join(*input.Protocols, ","))
		query += fmt.Sprintf(",protocols=string_to_array($%d,',')", len(args))
	}
	if input.RatioMicro != nil {
		if *input.RatioMicro <= 0 {
			return Binding{}, ErrInvalid
		}
		args = append(args, *input.RatioMicro)
		query += fmt.Sprintf(",ratio_micro=$%d", len(args))
	}
	if input.Priority != nil {
		args = append(args, *input.Priority)
		query += fmt.Sprintf(",priority=$%d", len(args))
	}
	if input.Weight != nil {
		if *input.Weight < 0 || *input.Weight > 10000 {
			return Binding{}, ErrInvalid
		}
		args = append(args, *input.Weight)
		query += fmt.Sprintf(",weight=$%d", len(args))
	}
	if input.Status != nil {
		if *input.Status != "active" && *input.Status != "disabled" {
			return Binding{}, ErrInvalid
		}
		args = append(args, *input.Status)
		query += fmt.Sprintf(",status=$%d", len(args))
	}
	if len(args) == 0 {
		return current, nil
	}
	args = append(args, id)
	query += fmt.Sprintf(" WHERE id=$%d", len(args))
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return Binding{}, err
	}
	return s.getBinding(ctx, id)
}

func (s *Store) getBinding(ctx context.Context, id int64) (Binding, error) {
	item := Binding{}
	protocols := ""
	err := s.db.QueryRowContext(ctx, `
		SELECT b.id,b.model_id,m.name,b.channel_id,c.name,b.upstream_model_id,array_to_string(b.protocols,','),
		       b.ratio_micro,b.priority,b.weight,b.status,b.created_at,b.updated_at
		FROM model_channel_bindings b
		JOIN models m ON m.id=b.model_id
		JOIN channels c ON c.id=b.channel_id WHERE b.id=$1`, id).
		Scan(&item.ID, &item.ModelID, &item.ModelCode, &item.ChannelID, &item.ChannelName, &item.UpstreamModelID,
			&protocols, &item.RatioMicro, &item.Priority, &item.Weight, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Binding{}, ErrNotFound
	}
	if err != nil {
		return Binding{}, err
	}
	item.Protocols = parseProtocols(protocols)
	return item, nil
}

func (s *Store) ListPriceVersions(ctx context.Context, modelID string) ([]Price, error) {
	query := `SELECT id,model,version_no,input_price_micro_yuan_per_million,output_price_micro_yuan_per_million,
	          cache_read_price_micro_yuan_per_million,cache_write_price_micro_yuan_per_million,
	          input_credit_coeff_micro,cached_input_credit_coeff_micro,output_credit_coeff_micro,
	          status,reason,effective_at,created_at,published_at FROM model_price_versions`
	args := []any{}
	if modelID != "" {
		args = append(args, modelID)
		query += " WHERE model=$1"
	}
	query += " ORDER BY version_no DESC LIMIT 200"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Price{}
	for rows.Next() {
		item := Price{}
		var inputCoeff, cachedCoeff, outputCoeff int64
		if err := rows.Scan(&item.ID, &item.ModelID, &item.VersionNo,
			&item.InputPriceMicroYuanPerMillion, &item.OutputPriceMicroYuanPerMillion,
			&item.CacheReadPriceMicroYuanPerMillion, &item.CacheWritePriceMicroYuanPerMillion,
			&inputCoeff, &cachedCoeff, &outputCoeff,
			&item.Status, &item.Reason, &item.EffectiveAt, &item.CreatedAt,
			&item.PublishedAt); err != nil {
			return nil, err
		}
		item.InputCreditCoeff = coeffFromMicro(inputCoeff)
		item.CachedInputCreditCoeff = coeffFromMicro(cachedCoeff)
		item.OutputCreditCoeff = coeffFromMicro(outputCoeff)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreatePriceVersion(ctx context.Context, input CreatePriceInput) (Price, error) {
	if input.InputPriceMicroYuanPerMillion < 0 || input.OutputPriceMicroYuanPerMillion < 0 ||
		input.CacheReadPriceMicroYuanPerMillion < 0 || input.CacheWritePriceMicroYuanPerMillion < 0 ||
		input.InputCreditCoeffMicro < 0 || input.CachedInputCreditCoeffMicro < 0 || input.OutputCreditCoeffMicro < 0 {
		return Price{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Price{}, err
	}
	defer tx.Rollback()
	var versionNo int64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(version_no),0)+1 FROM model_price_versions WHERE model=$1`, input.ModelID).Scan(&versionNo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Price{}, ErrNotFound
		}
		return Price{}, err
	}
	var modelCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM models WHERE name=$1`, input.ModelID).Scan(&modelCount); err != nil {
		return Price{}, err
	}
	if modelCount == 0 {
		return Price{}, ErrNotFound
	}
	effective := time.Now().UTC()
	if input.EffectiveAt != nil {
		effective = *input.EffectiveAt
	}
	item := Price{ModelID: input.ModelID, VersionNo: versionNo}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO model_price_versions(model,version_no,input_price_micro_yuan_per_million,output_price_micro_yuan_per_million,
			cache_read_price_micro_yuan_per_million,cache_write_price_micro_yuan_per_million,
			input_credit_coeff_micro,cached_input_credit_coeff_micro,output_credit_coeff_micro,
			status,reason,effective_at,created_by)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft',$10,$11,$12)
		RETURNING id,status,created_at`,
		item.ModelID, versionNo, input.InputPriceMicroYuanPerMillion, input.OutputPriceMicroYuanPerMillion,
		input.CacheReadPriceMicroYuanPerMillion, input.CacheWritePriceMicroYuanPerMillion,
		input.InputCreditCoeffMicro, input.CachedInputCreditCoeffMicro, input.OutputCreditCoeffMicro,
		input.Reason, effective, input.CreatedBy).Scan(&item.ID, &item.Status, &item.CreatedAt)
	if err != nil {
		return Price{}, mapError(err)
	}
	item.InputPriceMicroYuanPerMillion = input.InputPriceMicroYuanPerMillion
	item.OutputPriceMicroYuanPerMillion = input.OutputPriceMicroYuanPerMillion
	item.CacheReadPriceMicroYuanPerMillion = input.CacheReadPriceMicroYuanPerMillion
	item.CacheWritePriceMicroYuanPerMillion = input.CacheWritePriceMicroYuanPerMillion
	item.InputCreditCoeff = coeffFromMicro(input.InputCreditCoeffMicro)
	item.CachedInputCreditCoeff = coeffFromMicro(input.CachedInputCreditCoeffMicro)
	item.OutputCreditCoeff = coeffFromMicro(input.OutputCreditCoeffMicro)
	item.Reason = input.Reason
	item.EffectiveAt = effective
	return item, tx.Commit()
}

func (s *Store) PublishPriceVersion(ctx context.Context, id int64) (Price, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Price{}, err
	}
	defer tx.Rollback()
	var model string
	err = tx.QueryRowContext(ctx, `SELECT model FROM model_price_versions WHERE id=$1 AND status='draft' FOR UPDATE`, id).Scan(&model)
	if errors.Is(err, sql.ErrNoRows) {
		return Price{}, ErrInvalid
	}
	if err != nil {
		return Price{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE model_price_versions SET status='retired' WHERE model=$1 AND status='active'`, model); err != nil {
		return Price{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE model_price_versions SET status='active',published_at=now()
		WHERE id=$1 AND status='draft'`, id); err != nil {
		return Price{}, err
	}
	if err := tx.Commit(); err != nil {
		return Price{}, err
	}
	items, err := s.ListPriceVersions(ctx, "")
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return Price{}, ErrNotFound
}

func protocolsSubset(values, allowed []string) bool {
	for _, value := range values {
		if !contains(allowed, value) {
			return false
		}
	}
	return true
}

func mapError(err error) error {
	var pgErr interface{ Error() string }
	if errors.As(err, &pgErr) && strings.Contains(err.Error(), "duplicate key") {
		return ErrDuplicate
	}
	if strings.Contains(err.Error(), "duplicate key") {
		return ErrDuplicate
	}
	return err
}

func (s *Store) decryptedKey(value string) string { return DecryptAPIKey(value, s.encryptionKey) }

func (s *Store) GetModelByID(ctx context.Context, id int64) (Model, error) {
	var publicID string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM models WHERE id=$1`, id).Scan(&publicID)
	if errors.Is(err, sql.ErrNoRows) {
		return Model{}, ErrNotFound
	}
	if err != nil {
		return Model{}, err
	}
	return s.GetModel(ctx, publicID)
}
