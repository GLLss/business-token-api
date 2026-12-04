package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrUnauthorized = errors.New("unauthorized")
var ErrForbidden = errors.New("forbidden")
var ErrInvalidCredentials = errors.New("invalid email or password")

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Login(ctx context.Context, email, password string, sessionTTL time.Duration) (string, *Session, error) {
	var user User
	var passwordHash string
	var role string
	err := s.db.QueryRowContext(ctx, `
        SELECT u.id, u.email, u.password_hash, u.display_name, r.role
        FROM users u
        JOIN user_roles r ON r.user_id = u.id
        WHERE u.email = $1 AND u.status = 'active'`, email).
		Scan(&user.ID, &user.Email, &passwordHash, &user.DisplayName, &role)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return "", nil, ErrInvalidCredentials
	}
	token, err := generateToken()
	if err != nil {
		return "", nil, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, hashToken(token), user.ID, time.Now().Add(sessionTTL))
	if err != nil {
		return "", nil, err
	}
	return token, &Session{TokenHash: hashToken(token), User: user, Role: role}, nil
}

func (s *Store) GetSession(ctx context.Context, token string) (*Session, error) {
	session := &Session{}
	err := s.db.QueryRowContext(ctx, `
        SELECT s.token_hash, s.expires_at, u.id, u.email, u.display_name, r.role
        FROM sessions s
        JOIN users u ON u.id = s.user_id AND u.status = 'active'
        JOIN user_roles r ON r.user_id = u.id
        WHERE s.token_hash = $1`, hashToken(token)).
		Scan(&session.TokenHash, &session.ExpiresAt, &session.User.ID, &session.User.Email, &session.User.DisplayName, &session.Role)
	if err != nil || session.ExpiresAt.Before(time.Now()) {
		return nil, ErrUnauthorized
	}
	return session, nil
}

func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
	return err
}

func (s *Store) ListAPIKeys(ctx context.Context, userID int64) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,user_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at
		FROM api_keys WHERE user_id=$1 AND status <> 'deleted' ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []APIKey{}
	for rows.Next() {
		key := APIKey{}
		var allowedModels string
		if err := rows.Scan(&key.ID, &key.UserID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute, &key.Status, &key.ExpiresAt, &key.LastUsedAt, &key.RotatedAt, &key.CreatedAt); err != nil {
			return nil, err
		}
		key.AllowedModels = splitModels(allowedModels)
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, userID int64, options CreateAPIKeyOptions) (APIKey, string, error) {
	if options.KeyType == "" {
		options.KeyType = "standard"
	}
	if options.RateLimitPerMinute <= 0 {
		options.RateLimitPerMinute = 60
	}
	var expiresAt *time.Time
	if options.ExpiresInDays > 0 {
		expiry := time.Now().AddDate(0, 0, options.ExpiresInDays)
		expiresAt = &expiry
	}
	secret, err := generateToken()
	if err != nil {
		return APIKey{}, "", err
	}
	plaintext := "sk-" + secret
	key := APIKey{UserID: userID, Name: options.Name, KeyPrefix: plaintext[:10], KeyType: options.KeyType,
		AllowedModels: options.AllowedModels, RateLimitPerMinute: options.RateLimitPerMinute, Status: "active", ExpiresAt: expiresAt}
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO api_keys(user_id,name,key_hash,key_prefix,key_type,allowed_models,rate_limit_per_minute,expires_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$1) RETURNING id,created_at`,
		userID, options.Name, hashToken(plaintext), key.KeyPrefix, key.KeyType, options.AllowedModels, key.RateLimitPerMinute, expiresAt).
		Scan(&key.ID, &key.CreatedAt)
	return key, plaintext, err
}

func (s *Store) AuthenticateAPIKey(ctx context.Context, plaintext string) (APIKey, User, string, error) {
	key := APIKey{}
	user := User{}
	var role string
	var allowedModels string
	err := s.db.QueryRowContext(ctx, `
        SELECT k.id,k.user_id,k.key_type,array_to_string(k.allowed_models,','),k.rate_limit_per_minute,k.status,k.expires_at,u.id,u.email,u.display_name,r.role
        FROM api_keys k
        JOIN users u ON u.id = k.user_id AND u.status = 'active'
        JOIN user_roles r ON r.user_id = u.id
        WHERE k.key_hash = $1 AND k.status = 'active'`, hashToken(plaintext)).
		Scan(&key.ID, &key.UserID, &key.KeyType, &allowedModels, &key.RateLimitPerMinute, &key.Status, &key.ExpiresAt, &user.ID, &user.Email, &user.DisplayName, &role)
	if err != nil {
		return APIKey{}, User{}, "", ErrUnauthorized
	}
	key.AllowedModels = splitModels(allowedModels)
	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now()) {
		return APIKey{}, User{}, "", ErrUnauthorized
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at=now() WHERE id=$1`, key.ID)
	return key, user, role, nil
}

func (s *Store) GetModel(ctx context.Context, name string) (Model, error) {
	model := Model{}
	err := s.db.QueryRowContext(ctx, `SELECT id, name, status FROM models WHERE name = $1 AND status = 'active'`, name).
		Scan(&model.ID, &model.Name, &model.Status)
	return model, err
}

func (s *Store) CreateRequestLog(ctx context.Context, log RequestLog) error {
	_, err := s.db.ExecContext(ctx, `
        INSERT INTO request_logs(
            user_id, api_key_id, request_id, trace_id, model, status, upstream_status,
            prompt_tokens, completion_tokens, total_tokens, latency_ms, error,
            stream, first_token_latency_ms, upstream_disconnected
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		log.UserID, log.APIKeyID, log.RequestID, log.TraceID, log.Model, log.Status, log.UpstreamStatus,
		log.PromptTokens, log.CompletionTokens, log.TotalTokens, log.LatencyMS, log.Error,
		log.Stream, log.FirstTokenLatencyMS, log.UpstreamDisconnected)
	return err
}

func (s *Store) ListRequestLogs(ctx context.Context, filter RequestLogFilter) ([]RequestLog, error) {
	where := "WHERE user_id = $1"
	args := []any{filter.UserID}
	if filter.Model != "" {
		args = append(args, filter.Model)
		where += fmt.Sprintf(" AND model = $%d", len(args))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if filter.APIKeyID != 0 {
		args = append(args, filter.APIKeyID)
		where += fmt.Sprintf(" AND api_key_id = $%d", len(args))
	}
	if !filter.Since.IsZero() {
		args = append(args, filter.Since)
		where += fmt.Sprintf(" AND created_at >= $%d", len(args))
	}
	if !filter.Until.IsZero() {
		args = append(args, filter.Until)
		where += fmt.Sprintf(" AND created_at <= $%d", len(args))
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := fmt.Sprintf(`SELECT id, user_id, api_key_id, request_id, trace_id, model, status, upstream_status, prompt_tokens, completion_tokens, total_tokens, latency_ms, error, stream, first_token_latency_ms, upstream_disconnected, created_at FROM request_logs %s ORDER BY created_at DESC LIMIT %d`, where, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := []RequestLog{}
	for rows.Next() {
		log := RequestLog{}
		var logError sql.NullString
		if err := rows.Scan(&log.ID, &log.UserID, &log.APIKeyID, &log.RequestID, &log.TraceID, &log.Model, &log.Status, &log.UpstreamStatus, &log.PromptTokens, &log.CompletionTokens, &log.TotalTokens, &log.LatencyMS, &logError, &log.Stream, &log.FirstTokenLatencyMS, &log.UpstreamDisconnected, &log.CreatedAt); err != nil {
			return nil, err
		}
		log.Error = logError.String
		logs = append(logs, log)
	}
	return logs, rows.Err()
}

func (s *Store) GetRequestLog(ctx context.Context, userID, id int64) (RequestLog, error) {
	log := RequestLog{}
	var logError sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, user_id, api_key_id, request_id, trace_id, model, status, upstream_status, prompt_tokens, completion_tokens, total_tokens, latency_ms, error, stream, first_token_latency_ms, upstream_disconnected, created_at FROM request_logs WHERE id = $1 AND user_id = $2`, id, userID).
		Scan(&log.ID, &log.UserID, &log.APIKeyID, &log.RequestID, &log.TraceID, &log.Model, &log.Status, &log.UpstreamStatus, &log.PromptTokens, &log.CompletionTokens, &log.TotalTokens, &log.LatencyMS, &logError, &log.Stream, &log.FirstTokenLatencyMS, &log.UpstreamDisconnected, &log.CreatedAt)
	log.Error = logError.String
	return log, err
}

func generateToken() (string, error) {
	buffer := make([]byte, 24)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func splitModels(value string) []string {
	if value == "" {
		return []string{}
	}
	return strings.Split(value, ",")
}

func (s *Store) RotateAPIKey(ctx context.Context, userID, keyID int64) (APIKey, string, error) {
	secret, err := generateToken()
	if err != nil {
		return APIKey{}, "", err
	}
	plaintext := "sk-" + secret
	key := APIKey{}
	var allowedModels string
	err = s.db.QueryRowContext(ctx, `
		UPDATE api_keys SET key_hash=$3,key_prefix=$4,rotated_at=now(),status='active'
		WHERE id=$1 AND user_id=$2 AND status <> 'deleted'
		RETURNING id,user_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at`,
		keyID, userID, hashToken(plaintext), plaintext[:10]).
		Scan(&key.ID, &key.UserID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute,
			&key.Status, &key.ExpiresAt, &key.LastUsedAt, &key.RotatedAt, &key.CreatedAt)
	if err != nil {
		return APIKey{}, "", err
	}
	key.AllowedModels = splitModels(allowedModels)
	return key, plaintext, nil
}

func (s *Store) UpdateAPIKeyStatus(ctx context.Context, userID, keyID int64, status string) (APIKey, error) {
	key := APIKey{}
	var allowedModels string
	err := s.db.QueryRowContext(ctx, `
		UPDATE api_keys SET status=$3 WHERE id=$1 AND user_id=$2 AND status <> 'deleted'
		RETURNING id,user_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at`,
		keyID, userID, status).
		Scan(&key.ID, &key.UserID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute,
			&key.Status, &key.ExpiresAt, &key.LastUsedAt, &key.RotatedAt, &key.CreatedAt)
	key.AllowedModels = splitModels(allowedModels)
	return key, err
}

func (s *Store) CreateOperationAudit(ctx context.Context, audit OperationAudit) error {
	detail, err := json.Marshal(audit.Detail)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO operation_audits(actor_user_id,target_user_id,resource_type,resource_id,action,detail)
		VALUES ($1,$2,$3,$4,$5,$6)`, audit.ActorUserID, audit.TargetUserID, audit.ResourceType, audit.ResourceID, audit.Action, detail)
	return err
}

func (s *Store) ListOperationAudits(ctx context.Context, userID int64, limit int) ([]OperationAudit, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,actor_user_id,COALESCE(target_user_id,0),resource_type,COALESCE(resource_id,0),action,detail,created_at
		FROM operation_audits WHERE actor_user_id=$1 ORDER BY id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	audits := []OperationAudit{}
	for rows.Next() {
		audit := OperationAudit{}
		var detail []byte
		if err := rows.Scan(&audit.ID, &audit.ActorUserID, &audit.TargetUserID, &audit.ResourceType, &audit.ResourceID, &audit.Action, &detail, &audit.CreatedAt); err != nil {
			return nil, err
		}
		audit.Detail = map[string]any{}
		if len(detail) > 0 {
			if err := json.Unmarshal(detail, &audit.Detail); err != nil {
				return nil, err
			}
		}
		audits = append(audits, audit)
	}
	return audits, rows.Err()
}
