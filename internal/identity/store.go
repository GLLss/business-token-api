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
var ErrEmailExists = errors.New("email already registered")
var ErrPhoneExists = errors.New("phone already registered")
var ErrInvalidPhone = errors.New("valid phone number is required")
var ErrInvalidCode = errors.New("verification code must be 6 digits")
var ErrPhoneUnavailable = errors.New("phone number account is unavailable")

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// RegisterOptions collects phone verification-code registration input.
// Email is optional; the verification code is format-checked only because no
// SMS provider is integrated yet.
type RegisterOptions struct {
	Phone       string
	Code        string
	Email       string
	DisplayName string
}

// normalizePhone trims the input and validates the mainland China mobile
// format (11 digits starting with 1).
func normalizePhone(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if len(phone) != 11 || phone[0] != '1' {
		return "", ErrInvalidPhone
	}
	for _, digit := range phone {
		if digit < '0' || digit > '9' {
			return "", ErrInvalidPhone
		}
	}
	return phone, nil
}

func isValidCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// Register creates an external account by phone + verification code, or
// activates a pending account that was pre-created by seat allocation with the
// same phone number. Email is optional; a provided email must be globally
// unique. Duplicate phones return ErrPhoneExists.
func (s *Store) Register(ctx context.Context, options RegisterOptions) (User, error) {
	phone, err := normalizePhone(options.Phone)
	if err != nil {
		return User{}, err
	}
	if !isValidCode(strings.TrimSpace(options.Code)) {
		return User{}, ErrInvalidCode
	}
	email := strings.ToLower(strings.TrimSpace(options.Email))
	displayName := strings.TrimSpace(options.DisplayName)
	if email != "" && !strings.Contains(email, "@") {
		return User{}, errors.New("valid email is required")
	}
	if displayName == "" {
		displayName = phone
	}
	user := User{}
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO users(email,phone,password_hash,display_name,status)
		VALUES(NULLIF($1,''),$2,'',$3,'active')
		RETURNING id,email,display_name,status`, email, phone, displayName).
		Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status)
	if err == nil {
		return user, nil
	}
	if !isUniqueViolation(err) {
		// Fall through to the pending-activation path below on constraint
		// conflicts only; anything else is a real failure.
		if !strings.Contains(err.Error(), "duplicate key") {
			return User{}, err
		}
	}
	// A row with the same phone (pending invitation) or email may exist.
	var existingID int64
	var existingStatus string
	var existingEmail sql.NullString
	if err := s.db.QueryRowContext(ctx, `
		SELECT id,status,email FROM users WHERE phone=$1`, phone).
		Scan(&existingID, &existingStatus, &existingEmail); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrEmailExists
		}
		return User{}, err
	}
	switch existingStatus {
	case "pending":
		if _, err := s.db.ExecContext(ctx, `
			UPDATE users SET status='active',
				email=COALESCE(NULLIF($1,''),email),
				display_name=COALESCE(NULLIF($2,''),display_name)
			WHERE id=$3 AND status='pending'`, email, displayName, existingID); err != nil {
			return User{}, err
		}
	case "active":
		return User{}, ErrPhoneExists
	default:
		return User{}, ErrPhoneUnavailable
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT id,email,display_name,status FROM users WHERE id=$1`, existingID).
		Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status); err != nil {
		return User{}, err
	}
	return user, nil
}

// LoginByPhone issues a session for an active external account identified by
// phone number. The verification code is format-checked only (no SMS provider
// is integrated yet).
func (s *Store) LoginByPhone(ctx context.Context, phone, code string, sessionTTL time.Duration) (string, *Session, error) {
	phone, err := normalizePhone(phone)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}
	if !isValidCode(strings.TrimSpace(code)) {
		return "", nil, ErrInvalidCredentials
	}
	var user User
	err = s.db.QueryRowContext(ctx, `
		SELECT id,COALESCE(email,''),display_name,status FROM users
		WHERE phone=$1 AND status='active'`, phone).
		Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}
	token, err := generateToken()
	if err != nil {
		return "", nil, err
	}
	tokenHash := hashToken(token)
	expiresAt := time.Now().Add(sessionTTL)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ($1,$2,$3)`,
		tokenHash, user.ID, expiresAt); err != nil {
		return "", nil, err
	}
	session := &Session{TokenHash: tokenHash, User: user, UserType: "external", Role: RoleUser, ExpiresAt: expiresAt}
	return token, session, nil
}

func (s *Store) Login(ctx context.Context, email, password string, sessionTTL time.Duration, accountType string) (string, *Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if accountType != "internal" && accountType != "external" {
		return "", nil, errors.New("invalid account type")
	}
	var user User
	var passwordHash, role string
	if accountType == "internal" {
		err := s.db.QueryRowContext(ctx, `
			SELECT id,email,display_name,password_hash,role,status
			FROM internal_users
			WHERE lower(email)=$1 AND status='active'`, email).
			Scan(&user.ID, &user.Email, &user.DisplayName, &passwordHash, &role, &user.Status)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
			return "", nil, ErrInvalidCredentials
		}
	} else {
		err := s.db.QueryRowContext(ctx, `
			SELECT id,email,display_name,password_hash,status
			FROM users WHERE lower(email)=$1 AND status='active'`, email).
			Scan(&user.ID, &user.Email, &user.DisplayName, &passwordHash, &user.Status)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
			return "", nil, ErrInvalidCredentials
		}
		role = RoleUser
	}
	token, err := generateToken()
	if err != nil {
		return "", nil, err
	}
	tokenHash := hashToken(token)
	expiresAt := time.Now().Add(sessionTTL)
	if accountType == "internal" {
		_, err = s.db.ExecContext(ctx, `INSERT INTO internal_sessions(token_hash,internal_user_id,expires_at) VALUES ($1,$2,$3)`, tokenHash, user.ID, expiresAt)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ($1,$2,$3)`, tokenHash, user.ID, expiresAt)
	}
	if err != nil {
		return "", nil, err
	}
	return token, &Session{TokenHash: tokenHash, User: user, UserType: accountType, Role: role, ExpiresAt: expiresAt}, nil
}

func (s *Store) GetSession(ctx context.Context, token string) (*Session, error) {
	tokenHash := hashToken(token)
	session := &Session{UserType: "external", Role: RoleUser}
	err := s.db.QueryRowContext(ctx, `
		SELECT s.token_hash,s.expires_at,u.id,u.email,u.display_name,u.status
		FROM sessions s
		JOIN users u ON u.id=s.user_id AND u.status='active'
		WHERE s.token_hash=$1`, tokenHash).
		Scan(&session.TokenHash, &session.ExpiresAt, &session.User.ID, &session.User.Email, &session.User.DisplayName, &session.User.Status)
	if err == nil {
		if session.ExpiresAt.Before(time.Now()) {
			return nil, ErrUnauthorized
		}
		return session, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	session = &Session{UserType: "internal"}
	err = s.db.QueryRowContext(ctx, `
		SELECT s.token_hash,s.expires_at,u.id,u.email,u.display_name,u.role,u.status
		FROM internal_sessions s
		JOIN internal_users u ON u.id=s.internal_user_id AND u.status='active'
		WHERE s.token_hash=$1`, tokenHash).
		Scan(&session.TokenHash, &session.ExpiresAt, &session.User.ID, &session.User.Email, &session.User.DisplayName, &session.Role, &session.User.Status)
	if err != nil || session.ExpiresAt.Before(time.Now()) {
		return nil, ErrUnauthorized
	}
	return session, nil
}

func (s *Store) Logout(ctx context.Context, token string) error {
	tokenHash := hashToken(token)
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM internal_sessions WHERE token_hash=$1`, tokenHash)
	return err
}

func (s *Store) ListAPIKeys(ctx context.Context, userID int64) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,user_id,org_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at
		FROM api_keys WHERE user_id=$1 AND status <> 'deleted' ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []APIKey{}
	for rows.Next() {
		key := APIKey{}
		var allowedModels string
		var orgID sql.NullInt64
		if err := rows.Scan(&key.ID, &key.UserID, &orgID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute, &key.Status, &key.ExpiresAt, &key.LastUsedAt, &key.RotatedAt, &key.CreatedAt); err != nil {
			return nil, err
		}
		if orgID.Valid {
			key.OrgID = &orgID.Int64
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
	if options.OrgID != nil && *options.OrgID <= 0 {
		return APIKey{}, "", errors.New("invalid organization id")
	}
	allowedModels := options.AllowedModels
	if allowedModels == nil {
		allowedModels = []string{}
	}
	var expiresAt *time.Time
	if options.ExpiresInDays > 0 {
		expiry := time.Now().AddDate(0, 0, options.ExpiresInDays)
		expiresAt = &expiry
	}
	if options.OrgID != nil {
		var exists bool
		if err := s.db.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM org_users WHERE org_id=$1 AND user_id=$2)`,
			*options.OrgID, userID).Scan(&exists); err != nil {
			return APIKey{}, "", err
		}
		if !exists {
			return APIKey{}, "", ErrForbidden
		}
	}
	secret, err := generateToken()
	if err != nil {
		return APIKey{}, "", err
	}
	plaintext := "sk-" + secret
	key := APIKey{UserID: userID, OrgID: options.OrgID, Name: options.Name, KeyPrefix: plaintext[:10], KeyType: options.KeyType,
		AllowedModels: allowedModels, RateLimitPerMinute: options.RateLimitPerMinute,
		RateLimitPerSecond: 10, RateLimitTPM: 200000, ConcurrencyLimit: 20,
		Status: "active", ExpiresAt: expiresAt}
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO api_keys(user_id,org_id,name,key_hash,key_prefix,key_type,allowed_models,rate_limit_per_minute,expires_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$1) RETURNING id,created_at`,
		userID, options.OrgID, options.Name, hashToken(plaintext), key.KeyPrefix, key.KeyType, allowedModels, key.RateLimitPerMinute, expiresAt).
		Scan(&key.ID, &key.CreatedAt)
	return key, plaintext, err
}

func (s *Store) ListOrganizationsForUser(ctx context.Context, userID int64) ([]UserOrganization, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id,o.code,o.name,o.timezone,o.status,o.risk_level,o.health_score,o.created_at,o.updated_at,m.role
		FROM organizations o
		JOIN org_users m ON m.org_id=o.id AND m.user_id=$1
		ORDER BY o.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []UserOrganization{}
	for rows.Next() {
		item := UserOrganization{}
		if err := rows.Scan(&item.Organization.ID, &item.Organization.Code, &item.Organization.Name,
			&item.Organization.Timezone, &item.Organization.Status, &item.Organization.RiskLevel,
			&item.Organization.HealthScore, &item.Organization.CreatedAt, &item.Organization.UpdatedAt, &item.Role); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListOrganizationMembers(ctx context.Context, orgID int64) ([]OrganizationMember, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.org_id,m.user_id,COALESCE(NULLIF(m.email,''),COALESCE(u.email,'')),
		       COALESCE(NULLIF(m.display_name,''),u.display_name),m.role,u.status,
		       (SELECT MAX(r.created_at) FROM request_logs r WHERE r.user_id=u.id),m.created_at
		FROM org_users m
		JOIN users u ON u.id=m.user_id
		WHERE m.org_id=$1
		ORDER BY m.role='admin' DESC,m.created_at,u.id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []OrganizationMember{}
	for rows.Next() {
		item := OrganizationMember{}
		if err := rows.Scan(&item.OrgID, &item.UserID, &item.Email, &item.DisplayName, &item.Role,
			&item.Status, &item.LastActiveAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateOrganization(ctx context.Context, options CreateOrganizationOptions) (Organization, error) {
	options.Code = strings.ToLower(strings.TrimSpace(options.Code))
	options.Name = strings.TrimSpace(options.Name)
	options.AdminEmail = strings.TrimSpace(options.AdminEmail)
	if options.Timezone == "" {
		options.Timezone = "Asia/Shanghai"
	}
	if options.Code == "" || options.Name == "" || options.AdminEmail == "" {
		return Organization{}, errors.New("organization code, name, and administrator email are required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Organization{}, err
	}
	defer tx.Rollback()
	var adminID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE lower(email)=lower($1) AND status='active'`, options.AdminEmail).
		Scan(&adminID); err != nil {
		return Organization{}, err
	}
	organization := Organization{}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO organizations(code,name,timezone,status,risk_level,health_score)
		VALUES($1,$2,$3,'active','low',100)
		RETURNING id,code,name,timezone,status,risk_level,health_score,created_at,updated_at`,
		options.Code, options.Name, options.Timezone).
		Scan(&organization.ID, &organization.Code, &organization.Name, &organization.Timezone,
			&organization.Status, &organization.RiskLevel, &organization.HealthScore, &organization.CreatedAt, &organization.UpdatedAt)
	if err != nil {
		return Organization{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_users(org_id,user_id,role) VALUES($1,$2,'admin')`, organization.ID, adminID); err != nil {
		return Organization{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_settings(org_id) VALUES($1)`, organization.ID); err != nil {
		return Organization{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO org_access_rules(org_id,access_region,allowed_cidrs,dns_policy,failover_region,latency_policy)
		VALUES($1,'*','{0.0.0.0/0,::/0}','direct','*','latency')`, organization.ID); err != nil {
		return Organization{}, err
	}
	return organization, tx.Commit()
}

func (s *Store) ResolveOrganizationID(ctx context.Context, userID int64, requested *int64) (int64, string, error) {
	if requested != nil && *requested > 0 {
		role := ""
		if err := s.db.QueryRowContext(ctx, `
			SELECT role FROM org_users WHERE org_id=$1 AND user_id=$2`, *requested, userID).Scan(&role); err != nil {
			return 0, "", err
		}
		return *requested, role, nil
	}
	orgID := int64(0)
	role := ""
	if err := s.db.QueryRowContext(ctx, `
		SELECT org_id,role FROM org_users WHERE user_id=$1 ORDER BY org_id LIMIT 1`, userID).Scan(&orgID, &role); err != nil {
		return 0, "", err
	}
	return orgID, role, nil
}

func (s *Store) SetOrganizationAdmin(ctx context.Context, orgID, userID int64) (OrganizationMember, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrganizationMember{}, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_users WHERE org_id=$1 AND user_id=$2)`, orgID, userID).Scan(&exists); err != nil {
		return OrganizationMember{}, err
	}
	if !exists {
		return OrganizationMember{}, sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_users SET role='member' WHERE org_id=$1 AND role='admin'`, orgID); err != nil {
		return OrganizationMember{}, err
	}
	item := OrganizationMember{}
	err = tx.QueryRowContext(ctx, `
		UPDATE org_users SET role='admin' WHERE org_id=$1 AND user_id=$2
		RETURNING org_id,user_id,(SELECT email FROM users WHERE id=$2),(SELECT display_name FROM users WHERE id=$2),
		          role,(SELECT status FROM users WHERE id=$2),(SELECT created_at FROM org_users WHERE org_id=$1 AND user_id=$2)`,
		orgID, userID).
		Scan(&item.OrgID, &item.UserID, &item.Email, &item.DisplayName, &item.Role, &item.Status, &item.CreatedAt)
	if err != nil {
		return OrganizationMember{}, err
	}
	return item, tx.Commit()
}

func (s *Store) AddOrganizationMember(ctx context.Context, orgID int64, options AddOrganizationMemberOptions) (OrganizationMember, error) {
	if options.Role == "" {
		options.Role = "member"
	}
	if options.Role != "member" && options.Role != "admin" {
		return OrganizationMember{}, errors.New("invalid organization role")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrganizationMember{}, err
	}
	defer tx.Rollback()
	var userID int64
	var email, displayName, status string
	if err := tx.QueryRowContext(ctx, `SELECT id,email,display_name,status FROM users WHERE lower(email)=lower($1)`, strings.TrimSpace(options.Email)).
		Scan(&userID, &email, &displayName, &status); err != nil {
		return OrganizationMember{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_users(org_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, orgID, userID, "member"); err != nil {
		return OrganizationMember{}, err
	}
	item := OrganizationMember{OrgID: orgID, UserID: userID, Email: email, DisplayName: displayName, Role: "member", Status: status}
	if options.Role == "admin" {
		if _, err := tx.ExecContext(ctx, `UPDATE org_users SET role='member' WHERE org_id=$1 AND role='admin'`, orgID); err != nil {
			return OrganizationMember{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_users SET role='admin' WHERE org_id=$1 AND user_id=$2`, orgID, userID); err != nil {
			return OrganizationMember{}, err
		}
		item.Role = "admin"
	}
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM org_users WHERE org_id=$1 AND user_id=$2`, orgID, userID).Scan(&item.CreatedAt); err != nil {
		return OrganizationMember{}, err
	}
	return item, tx.Commit()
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

// isUniqueViolation detects PostgreSQL unique constraint errors without
// depending on the driver's error type (works for pgx and lib/pq).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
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

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullInt64Value(value int64) any {
	if value == 0 {
		return nil
	}
	return value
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
		RETURNING id,user_id,org_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at`,
		keyID, userID, hashToken(plaintext), plaintext[:10]).
		Scan(&key.ID, &key.UserID, &key.OrgID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute,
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
		RETURNING id,user_id,org_id,name,key_prefix,key_type,array_to_string(allowed_models,','),rate_limit_per_minute,status,expires_at,last_used_at,rotated_at,created_at`,
		keyID, userID, status).
		Scan(&key.ID, &key.UserID, &key.OrgID, &key.Name, &key.KeyPrefix, &key.KeyType, &allowedModels, &key.RateLimitPerMinute,
			&key.Status, &key.ExpiresAt, &key.LastUsedAt, &key.RotatedAt, &key.CreatedAt)
	key.AllowedModels = splitModels(allowedModels)
	return key, err
}

func (s *Store) CreateOperationAudit(ctx context.Context, audit OperationAudit) error {
	if audit.ActorType == "" {
		audit.ActorType = "external"
	}
	if audit.TargetUserID != 0 && audit.TargetType == "" {
		audit.TargetType = "external"
	}
	detail, err := json.Marshal(audit.Detail)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO operation_audits(actor_type,actor_user_id,target_type,target_user_id,resource_type,resource_id,action,detail)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		audit.ActorType, audit.ActorUserID, nullString(audit.TargetType), nullInt64Value(audit.TargetUserID),
		audit.ResourceType, audit.ResourceID, audit.Action, detail)
	return err
}

func (s *Store) ListOperationAudits(ctx context.Context, userID int64, limit int) ([]OperationAudit, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,actor_type,actor_user_id,COALESCE(target_type,''),COALESCE(target_user_id,0),
		       resource_type,COALESCE(resource_id,0),action,detail,created_at
		FROM operation_audits WHERE actor_type='external' AND actor_user_id=$1
		ORDER BY id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	audits := []OperationAudit{}
	for rows.Next() {
		audit := OperationAudit{}
		var detail []byte
		if err := rows.Scan(&audit.ID, &audit.ActorType, &audit.ActorUserID, &audit.TargetType, &audit.TargetUserID, &audit.ResourceType, &audit.ResourceID, &audit.Action, &detail, &audit.CreatedAt); err != nil {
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

func (s *Store) AuthenticateGatewayKey(ctx context.Context, plaintext, remoteAddr string) (GatewayContext, error) {
	gateway := GatewayContext{}
	var allowedModels string
	var keyOrgID, seatID sql.NullInt64
	var keyExpires sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT k.id,k.user_id,k.org_id,k.seat_id,COALESCE(k.project_id,''),k.key_type,
		       array_to_string(k.allowed_models,','),k.rate_limit_per_minute,k.rate_limit_per_second,
		       k.rate_limit_tpm,k.concurrency_limit,k.expires_at,
		       u.id,COALESCE(u.email,''),u.display_name,u.status,
		       u.rate_limit_per_second,u.rate_limit_per_minute,u.rate_limit_tpm,u.concurrency_limit
		FROM api_keys k
		JOIN users u ON u.id=k.user_id AND u.status='active'
		WHERE k.key_hash=$1 AND k.status='active'`, hashToken(plaintext)).
		Scan(&gateway.APIKey.ID, &gateway.APIKey.UserID, &keyOrgID, &seatID, &gateway.APIKey.ProjectID,
			&gateway.APIKey.KeyType, &allowedModels, &gateway.APIKey.RateLimitPerMinute,
			&gateway.APIKey.RateLimitPerSecond, &gateway.APIKey.RateLimitTPM, &gateway.APIKey.ConcurrencyLimit, &keyExpires,
			&gateway.User.ID, &gateway.User.Email, &gateway.User.DisplayName, &gateway.User.Status,
			&gateway.Limits.OwnerTPS, &gateway.Limits.OwnerRPM, &gateway.Limits.OwnerTPM, &gateway.Limits.OwnerConcurrency)
	if err != nil {
		return GatewayContext{}, &PolicyError{Status: 401, Code: "KEY_INVALID", Message: "invalid API key"}
	}
	if keyExpires.Valid && keyExpires.Time.Before(time.Now()) {
		return GatewayContext{}, &PolicyError{Status: 401, Code: "KEY_EXPIRED", Message: "API key expired"}
	}
	gateway.APIKey.AllowedModels = splitModels(allowedModels)
	if keyOrgID.Valid {
		gateway.APIKey.OrgID = &keyOrgID.Int64
	}
	if seatID.Valid {
		gateway.APIKey.SeatID = &seatID.Int64
	}

	allowedCIDRs := "0.0.0.0/0,::/0"
	if gateway.APIKey.OrgID != nil {
		var seatEffective, seatExpires sql.NullTime
		var seatType, seatProject, seatStatus string
		var seatTPS, seatRPM, seatTPM, seatConcurrency int64
		organization := &Organization{}
		gateway.Organization = organization
		err = s.db.QueryRowContext(ctx, `
			SELECT o.id,o.code,o.name,o.timezone,o.status,o.risk_level,
			       o.rate_limit_per_second,o.rate_limit_per_minute,o.rate_limit_tpm,o.concurrency_limit,
			       m.role,
			       COALESCE(s.seat_type,''),COALESCE(s.project_id,''),COALESCE(s.status,''),
			       s.effective_at,s.expires_at,
			       COALESCE(s.rate_limit_per_second,0),COALESCE(s.rate_limit_per_minute,0),
			       COALESCE(s.rate_limit_tpm,0),COALESCE(s.concurrency_limit,0),
			       COALESCE((SELECT array_to_string(a.allowed_cidrs,',') FROM org_access_rules a
			                 WHERE a.org_id=o.id AND a.enabled=true ORDER BY a.id LIMIT 1),'0.0.0.0/0,::/0')
			FROM organizations o
			JOIN org_users m ON m.org_id=o.id AND m.user_id=$2
			LEFT JOIN seats s ON s.id=$3 AND s.org_id=o.id
			WHERE o.id=$1`, *gateway.APIKey.OrgID, gateway.APIKey.UserID, seatID).
			Scan(
				&organization.ID, &organization.Code, &organization.Name, &organization.Timezone,
				&organization.Status, &organization.RiskLevel,
				&gateway.Limits.OwnerTPS, &gateway.Limits.OwnerRPM, &gateway.Limits.OwnerTPM, &gateway.Limits.OwnerConcurrency,
				&gateway.Role,
				&seatType, &seatProject, &seatStatus, &seatEffective, &seatExpires,
				&seatTPS, &seatRPM, &seatTPM, &seatConcurrency,
				&allowedCIDRs,
			)
		if err != nil {
			return GatewayContext{}, &PolicyError{Status: 403, Code: "ORG_MEMBERSHIP_INVALID", Message: "API key owner is not an active organization member"}
		}
		if gateway.Organization.Status != "active" {
			return GatewayContext{}, &PolicyError{Status: 403, Code: "ORG_NOT_ACTIVE", Message: "organization is not active"}
		}
		// Plan keys require an active synced subscription record.
		if gateway.APIKey.KeyType == "coding_plan" || gateway.APIKey.KeyType == "token_plan" {
			subscription, err := s.loadOrgSubscription(ctx, *gateway.APIKey.OrgID, gateway.APIKey.KeyType)
			if err != nil {
				return GatewayContext{}, &PolicyError{Status: 403, Code: "SUBSCRIPTION_REQUIRED", Message: "no active " + gateway.APIKey.KeyType + " subscription for this organization"}
			}
			gateway.Subscription = subscription
			if subscription.PlanLimits.OwnerTPS > 0 && subscription.PlanLimits.OwnerTPS < gateway.Limits.OwnerTPS {
				gateway.Limits.OwnerTPS = subscription.PlanLimits.OwnerTPS
			}
			if subscription.PlanLimits.OwnerRPM > 0 && subscription.PlanLimits.OwnerRPM < gateway.Limits.OwnerRPM {
				gateway.Limits.OwnerRPM = subscription.PlanLimits.OwnerRPM
			}
			if subscription.PlanLimits.OwnerTPM > 0 && subscription.PlanLimits.OwnerTPM < gateway.Limits.OwnerTPM {
				gateway.Limits.OwnerTPM = subscription.PlanLimits.OwnerTPM
			}
			if subscription.PlanLimits.OwnerConcurrency > 0 && subscription.PlanLimits.OwnerConcurrency < gateway.Limits.OwnerConcurrency {
				gateway.Limits.OwnerConcurrency = subscription.PlanLimits.OwnerConcurrency
			}
		}
		if seatID.Valid && seatID.Int64 > 0 {
			seat := &Seat{ID: seatID.Int64, OrgID: *gateway.APIKey.OrgID, SeatType: seatType,
				ProjectID: seatProject, Status: seatStatus}
			if seatEffective.Valid {
				seat.EffectiveAt = seatEffective.Time
			}
			if seatExpires.Valid {
				v := seatExpires.Time
				seat.ExpiresAt = &v
			}
			if seat.Status != "active" || time.Now().Before(seat.EffectiveAt) ||
				(seat.ExpiresAt != nil && time.Now().After(*seat.ExpiresAt)) {
				return GatewayContext{}, &PolicyError{Status: 403, Code: "SEAT_UNAVAILABLE", Message: "seat unavailable"}
			}
			gateway.Seat = seat
			gateway.Limits.SeatTPS = seatTPS
			gateway.Limits.SeatRPM = seatRPM
			gateway.Limits.SeatTPM = seatTPM
			gateway.Limits.SeatConcurrency = seatConcurrency
		}
	} else {
		gateway.Role = "personal"
	}
	gateway.Limits.KeyRPM = int64(gateway.APIKey.RateLimitPerMinute)
	gateway.Limits.KeyTPM = gateway.APIKey.RateLimitTPM
	gateway.Limits.KeyConcurrency = gateway.APIKey.ConcurrencyLimit
	if !ClientIPAllowed(splitModels(allowedCIDRs), remoteAddr) {
		return GatewayContext{}, &PolicyError{Status: 403, Code: "ACCESS_FORBIDDEN", Message: "access network is not allowed"}
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at=now() WHERE id=$1`, gateway.APIKey.ID)
	return gateway, nil
}

// loadOrgSubscription reads the active synced subscription record for an
// organization. Coding Plan and Token Plan live in dedicated tables because
// their entitlement fields differ; both project into the same runtime view.
func (s *Store) loadOrgSubscription(ctx context.Context, orgID int64, keyType string) (*Subscription, error) {
	table := "org_coding_plan_subscriptions"
	if keyType == "token_plan" {
		table = "org_token_plan_subscriptions"
	}
	sub := &Subscription{OrgID: orgID, Type: keyType}
	var planCode, planModels string
	var expires sql.NullTime
	err := s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT sub.id,sub.external_id,COALESCE(sub.tier,''),sub.status,sub.expires_at,
		       COALESCE(p.code,''),
		       COALESCE((SELECT array_to_string(array_agg(pvm.model),',') FROM plan_version_models pvm
		                 WHERE pvm.plan_version_id=sub.plan_version_id),''),
		       COALESCE(pv.rate_limit_tps,0),COALESCE(pv.rate_limit_rpm,0),
		       COALESCE(pv.rate_limit_tpm,0),COALESCE(pv.concurrency_limit,0)
		FROM %s sub
		LEFT JOIN plan_versions pv ON pv.id=sub.plan_version_id AND pv.status='active'
		LEFT JOIN plans p ON p.id=sub.plan_id
		WHERE sub.org_id=$1 AND sub.status='active'
		  AND sub.effective_at<=now() AND (sub.expires_at IS NULL OR sub.expires_at>now())
		ORDER BY sub.id DESC LIMIT 1`, table), orgID).
		Scan(&sub.ID, &sub.ExternalID, &sub.Tier, &sub.Status, &expires,
			&planCode, &planModels,
			&sub.PlanLimits.OwnerTPS, &sub.PlanLimits.OwnerRPM,
			&sub.PlanLimits.OwnerTPM, &sub.PlanLimits.OwnerConcurrency)
	if err != nil {
		return nil, err
	}
	sub.PlanCode = planCode
	sub.PlanModels = splitModels(planModels)
	if expires.Valid {
		v := expires.Time
		sub.ExpiresAt = &v
	}
	return sub, nil
}
