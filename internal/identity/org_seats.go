package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	SeatTypeCodingPlan = "coding_plan"
	SeatTypeTokenPlan  = "token_plan"
)

var (
	ErrInvalidSeatType         = errors.New("invalid seat type")
	ErrNoActivePlan            = errors.New("no active subscription for this plan type")
	ErrSubscriptionMissingPlan = errors.New("subscription has no plan reference")
	ErrSeatCapacity            = errors.New("seat capacity exhausted")
	ErrSeatAlreadyAllocated    = errors.New("user already holds an active seat of this type")
)

type OrganizationSeat struct {
	ID          int64      `json:"id"`
	SeatKey     string     `json:"seat_key"`
	SeatType    string     `json:"seat_type"`
	ProjectID   string     `json:"project_id"`
	Status      string     `json:"status"`
	UserID      int64      `json:"user_id"`
	Email       string     `json:"email"`
	DisplayName string     `json:"display_name"`
	Phone       string     `json:"phone"`
	BoundAt     time.Time  `json:"bound_at"`
	UnboundAt   *time.Time `json:"unbound_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

type OrganizationSeatOverview struct {
	Subscription   *Subscription      `json:"subscription,omitempty"`
	TotalSeats     int                `json:"total_seats"`
	AllocatedSeats int                `json:"allocated_seats"`
	Seats          []OrganizationSeat `json:"seats"`
}

// AllocateSeatOptions describes one seat allocation. The member is identified
// by phone number; display name and email are org-scoped values shown inside
// this organization and may differ from the account profile or from values in
// other organizations. Unregistered phones create a pending account that is
// activated automatically once the person registers with the same phone.
type AllocateSeatOptions struct {
	ActorID     int64
	Phone       string
	DisplayName string
	Email       string
	SeatType    string
	ProjectID   string
}

// OrganizationRole returns the caller's role within an organization, or
// ErrForbidden when the user is not a member.
func (s *Store) OrganizationRole(ctx context.Context, orgID, userID int64) (string, error) {
	role := ""
	err := s.db.QueryRowContext(ctx, `SELECT role FROM org_users WHERE org_id=$1 AND user_id=$2`, orgID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	}
	return role, err
}

func subscriptionTable(seatType string) string {
	if seatType == SeatTypeTokenPlan {
		return "org_token_plan_subscriptions"
	}
	return "org_coding_plan_subscriptions"
}

// ListOrganizationSeats returns the plan subscription capacity and all seats
// of the given type (active and released) for an organization. Member identity
// falls back from org-scoped values to the account profile.
func (s *Store) ListOrganizationSeats(ctx context.Context, orgID int64, seatType string) (OrganizationSeatOverview, error) {
	overview := OrganizationSeatOverview{Seats: []OrganizationSeat{}}
	if seatType != SeatTypeCodingPlan && seatType != SeatTypeTokenPlan {
		return overview, ErrInvalidSeatType
	}
	var totalSeats int
	var tier string
	var expires sql.NullTime
	err := s.db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT seat_count,tier,expires_at FROM %s
		WHERE org_id=$1 AND status='active' AND effective_at<=now() AND (expires_at IS NULL OR expires_at>now())
		ORDER BY id DESC LIMIT 1`, subscriptionTable(seatType)), orgID).
		Scan(&totalSeats, &tier, &expires)
	if err == nil {
		overview.Subscription = &Subscription{OrgID: orgID, Type: seatType, Tier: tier, Status: "active"}
		overview.TotalSeats = totalSeats
		if expires.Valid {
			v := expires.Time
			overview.Subscription.ExpiresAt = &v
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return overview, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM seats WHERE org_id=$1 AND seat_type=$2 AND status='active'`,
		orgID, seatType).Scan(&overview.AllocatedSeats); err != nil {
		return overview, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id,s.seat_key,s.seat_type,COALESCE(s.project_id,''),s.status,s.user_id,
		       COALESCE(NULLIF(ou.email,''),COALESCE(u.email,'')),
		       COALESCE(NULLIF(ou.display_name,''),u.display_name),
		       COALESCE(u.phone,''),s.bound_at,s.unbound_at,s.expires_at
		FROM seats s
		JOIN users u ON u.id=s.user_id
		LEFT JOIN org_users ou ON ou.org_id=s.org_id AND ou.user_id=s.user_id
		WHERE s.org_id=$1 AND s.seat_type=$2
		ORDER BY (s.status='active') DESC, s.id DESC LIMIT 200`, orgID, seatType)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		seat := OrganizationSeat{}
		if err := rows.Scan(&seat.ID, &seat.SeatKey, &seat.SeatType, &seat.ProjectID, &seat.Status,
			&seat.UserID, &seat.Email, &seat.DisplayName, &seat.Phone,
			&seat.BoundAt, &seat.UnboundAt, &seat.ExpiresAt); err != nil {
			return overview, err
		}
		overview.Seats = append(overview.Seats, seat)
	}
	return overview, rows.Err()
}

// AllocateSeat binds a member (identified by phone number) to a plan seat.
// The actor must be an organization administrator. Capacity is capped by the
// active subscription's seat_count, and one user can hold at most one active
// seat per seat type. Unregistered phones create a pending account that joins
// the organization immediately; registration with the same phone activates it.
func (s *Store) AllocateSeat(ctx context.Context, orgID int64, options AllocateSeatOptions) (OrganizationSeat, error) {
	if options.SeatType != SeatTypeCodingPlan && options.SeatType != SeatTypeTokenPlan {
		return OrganizationSeat{}, ErrInvalidSeatType
	}
	phone, err := normalizePhone(options.Phone)
	if err != nil {
		return OrganizationSeat{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrganizationSeat{}, err
	}
	defer tx.Rollback()
	if err := requireOrganizationAdmin(ctx, tx, orgID, options.ActorID); err != nil {
		return OrganizationSeat{}, err
	}
	userID, err := resolveOrCreateMemberUser(ctx, tx, phone, options.DisplayName)
	if err != nil {
		return OrganizationSeat{}, err
	}
	scopedEmail := strings.TrimSpace(options.Email)
	if scopedEmail != "" && !strings.Contains(scopedEmail, "@") {
		return OrganizationSeat{}, errors.New("valid email is required")
	}
	// Org membership with org-scoped identity; empty values keep existing ones.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO org_users(org_id,user_id,role,display_name,email)
		VALUES($1,$2,'member',NULLIF($3,''),NULLIF($4,''))
		ON CONFLICT (org_id,user_id) DO UPDATE SET
			display_name=COALESCE(EXCLUDED.display_name,org_users.display_name),
			email=COALESCE(EXCLUDED.email,org_users.email)`,
		orgID, userID, strings.TrimSpace(options.DisplayName), scopedEmail); err != nil {
		return OrganizationSeat{}, err
	}
	var planID sql.NullInt64
	var seatCount int
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(plan_id,0),seat_count FROM %s
		WHERE org_id=$1 AND status='active' AND effective_at<=now() AND (expires_at IS NULL OR expires_at>now())
		ORDER BY id DESC LIMIT 1`, subscriptionTable(options.SeatType)), orgID).
		Scan(&planID, &seatCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrganizationSeat{}, ErrNoActivePlan
		}
		return OrganizationSeat{}, err
	}
	if !planID.Valid || planID.Int64 <= 0 {
		return OrganizationSeat{}, ErrSubscriptionMissingPlan
	}
	var allocated int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM seats WHERE org_id=$1 AND seat_type=$2 AND status='active'`,
		orgID, options.SeatType).Scan(&allocated); err != nil {
		return OrganizationSeat{}, err
	}
	if allocated >= seatCount {
		return OrganizationSeat{}, ErrSeatCapacity
	}
	var existing int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM seats WHERE org_id=$1 AND seat_type=$2 AND user_id=$3 AND status='active'`,
		orgID, options.SeatType, userID).Scan(&existing); err != nil {
		return OrganizationSeat{}, err
	}
	if existing > 0 {
		return OrganizationSeat{}, ErrSeatAlreadyAllocated
	}
	seatKey := fmt.Sprintf("org-%d-%s-user-%d", orgID, options.SeatType, userID)
	seat := OrganizationSeat{}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO seats(org_id,plan_id,user_id,seat_key,seat_type,project_id,status,bound_at,unbound_at,effective_at)
		VALUES($1,$2,$3,$4,$5,NULLIF($6,''),'active',now(),NULL,now())
		ON CONFLICT (seat_key) DO UPDATE SET
			plan_id=EXCLUDED.plan_id,status='active',project_id=EXCLUDED.project_id,
			bound_at=now(),unbound_at=NULL,effective_at=now()
		RETURNING id,seat_key,seat_type,COALESCE(project_id,''),status,user_id,bound_at,unbound_at,expires_at`,
		orgID, planID.Int64, userID, seatKey, options.SeatType, options.ProjectID).
		Scan(&seat.ID, &seat.SeatKey, &seat.SeatType, &seat.ProjectID, &seat.Status,
			&seat.UserID, &seat.BoundAt, &seat.UnboundAt, &seat.ExpiresAt); err != nil {
		return OrganizationSeat{}, err
	}
	// Report the identity as seen inside this organization.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(NULLIF(ou.email,''),COALESCE(u.email,'')),
		       COALESCE(NULLIF(ou.display_name,''),u.display_name),
		       COALESCE(u.phone,'')
		FROM org_users ou JOIN users u ON u.id=ou.user_id
		WHERE ou.org_id=$1 AND ou.user_id=$2`, orgID, userID).
		Scan(&seat.Email, &seat.DisplayName, &seat.Phone); err != nil {
		return OrganizationSeat{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO seat_bindings(org_id,seat_id,user_id,binding_type,status,bound_at,unbound_at)
		VALUES($1,$2,$3,'user','active',now(),NULL)
		ON CONFLICT (seat_id,user_id,binding_type) DO UPDATE SET status='active',bound_at=now(),unbound_at=NULL`,
		orgID, seat.ID, userID); err != nil {
		return OrganizationSeat{}, err
	}
	return seat, tx.Commit()
}

// resolveOrCreateMemberUser finds an account by phone number; unknown phones
// get a pending account so the seat survives until the person registers.
func resolveOrCreateMemberUser(ctx context.Context, tx *sql.Tx, phone, displayName string) (int64, error) {
	var userID int64
	var status string
	err := tx.QueryRowContext(ctx, `SELECT id,status FROM users WHERE phone=$1`, phone).Scan(&userID, &status)
	if err == nil {
		switch status {
		case "active", "pending":
			return userID, nil
		default:
			return 0, ErrPhoneUnavailable
		}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = phone
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO users(email,phone,password_hash,display_name,status)
		VALUES(NULL,$1,'',$2,'pending')
		RETURNING id`, phone, name).Scan(&userID); err != nil {
		// A concurrent allocation for the same phone loses the race here;
		// report it as a conflict so the caller can retry.
		if isUniqueViolation(err) {
			return 0, ErrSeatAlreadyAllocated
		}
		return 0, err
	}
	return userID, nil
}

// ReleaseSeat unbinds an active seat so it no longer grants gateway access.
// The seat stays in history with status='unbound' and the binding record is
// marked accordingly.
func (s *Store) ReleaseSeat(ctx context.Context, orgID, actorID, seatID int64) (OrganizationSeat, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OrganizationSeat{}, err
	}
	defer tx.Rollback()
	if err := requireOrganizationAdmin(ctx, tx, orgID, actorID); err != nil {
		return OrganizationSeat{}, err
	}
	seat := OrganizationSeat{}
	if err := tx.QueryRowContext(ctx, `
		UPDATE seats SET status='unbound',unbound_at=now()
		WHERE id=$1 AND org_id=$2 AND status='active'
		RETURNING id,seat_key,seat_type,COALESCE(project_id,''),status,user_id,bound_at,unbound_at,expires_at`,
		seatID, orgID).
		Scan(&seat.ID, &seat.SeatKey, &seat.SeatType, &seat.ProjectID, &seat.Status,
			&seat.UserID, &seat.BoundAt, &seat.UnboundAt, &seat.ExpiresAt); err != nil {
		return OrganizationSeat{}, err
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(NULLIF(ou.email,''),COALESCE(u.email,'')),
		       COALESCE(NULLIF(ou.display_name,''),u.display_name),
		       COALESCE(u.phone,'')
		FROM org_users ou JOIN users u ON u.id=ou.user_id
		WHERE ou.org_id=$1 AND ou.user_id=$2`, orgID, seat.UserID).
		Scan(&seat.Email, &seat.DisplayName, &seat.Phone); err != nil {
		return OrganizationSeat{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE seat_bindings SET status='unbound',unbound_at=now() WHERE seat_id=$1 AND status='active'`, seatID); err != nil {
		return OrganizationSeat{}, err
	}
	return seat, tx.Commit()
}

func requireOrganizationAdmin(ctx context.Context, tx *sql.Tx, orgID, userID int64) error {
	role := ""
	err := tx.QueryRowContext(ctx, `SELECT role FROM org_users WHERE org_id=$1 AND user_id=$2`, orgID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	if role != "admin" {
		return ErrForbidden
	}
	return nil
}
