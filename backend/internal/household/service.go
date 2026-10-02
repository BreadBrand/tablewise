package household

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/auth"
)

var (
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("invite not found")
	ErrForbidden  = errors.New("not permitted to act on this invite")
)

const maxHouseholdSize = 2

type Member struct {
	UserID uuid.UUID
	Email  string
}

type Invite struct {
	ID             uuid.UUID
	HouseholdID    uuid.UUID
	InvitingUserID uuid.UUID
	InvitingEmail  string
	InvitedUserID  uuid.UUID
	InvitedEmail   string
	Status         string
	CreatedAt      time.Time
}

type Service struct {
	pool         *pgxpool.Pool
	disconnector SessionDisconnector
}

type SessionDisconnector interface {
	DisconnectUser(userID uuid.UUID)
}

func (s *Service) WithDisconnector(d SessionDisconnector) *Service {
	s.disconnector = d
	return s
}

func (s *Service) disconnect(userID uuid.UUID) {
	if s.disconnector != nil {
		s.disconnector.DisconnectUser(userID)
	}
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

func (s *Service) HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	var householdID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&householdID)
	return householdID, err
}

func (s *Service) Members(ctx context.Context, userID uuid.UUID) ([]Member, error) {
	householdID, err := s.HouseholdIDForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT hm.user_id, u.email FROM household_members hm
		 JOIN users u ON u.id = hm.user_id
		 WHERE hm.household_id = $1
		 ORDER BY hm.joined_at`,
		householdID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func householdSize(ctx context.Context, tx pgx.Tx, householdID uuid.UUID) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM household_members WHERE household_id = $1`, householdID).Scan(&count)
	return count, err
}

func (s *Service) Invite(ctx context.Context, invitingUserID uuid.UUID, invitedEmail string) (Invite, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback(ctx)

	invitedEmail = auth.NormalizeEmail(invitedEmail)
	var invitedUserID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, invitedEmail).Scan(&invitedUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invite{}, validationErrorf("no account found for %q — ask them to sign up first", invitedEmail)
		}
		return Invite{}, err
	}
	if invitedUserID == invitingUserID {
		return Invite{}, validationErrorf("you can't invite yourself")
	}

	var invitingHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, invitingUserID).Scan(&invitingHouseholdID); err != nil {
		return Invite{}, err
	}
	invitingSize, err := householdSize(ctx, tx, invitingHouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if invitingSize >= maxHouseholdSize {
		return Invite{}, validationErrorf("your household already has %d members", maxHouseholdSize)
	}

	var invitedHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, invitedUserID).Scan(&invitedHouseholdID); err != nil {
		return Invite{}, err
	}
	invitedSize, err := householdSize(ctx, tx, invitedHouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if invitedSize >= maxHouseholdSize {
		return Invite{}, validationErrorf("%q is already in a household of %d", invitedEmail, maxHouseholdSize)
	}

	var invite Invite
	err = tx.QueryRow(ctx,
		`WITH ins AS (
		   INSERT INTO household_invites (household_id, inviting_user_id, invited_user_id, status)
		   VALUES ($1, $2, $3, 'pending')
		   RETURNING id, household_id, inviting_user_id, invited_user_id, status, created_at
		 )
		 SELECT ins.id, ins.household_id, ins.inviting_user_id, u.email, ins.invited_user_id, ins.status, ins.created_at
		 FROM ins JOIN users u ON u.id = ins.inviting_user_id`,
		invitingHouseholdID, invitingUserID, invitedUserID,
	).Scan(&invite.ID, &invite.HouseholdID, &invite.InvitingUserID, &invite.InvitingEmail, &invite.InvitedUserID, &invite.Status, &invite.CreatedAt)
	if err != nil {
		return Invite{}, err
	}
	invite.InvitedEmail = invitedEmail

	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}
	return invite, nil
}

func (s *Service) ListInvites(ctx context.Context, userID uuid.UUID) (sent []Invite, received []Invite, err error) {
	rows, err := s.pool.Query(ctx,
		`SELECT hi.id, hi.household_id, hi.inviting_user_id, iu.email, hi.invited_user_id, tu.email, hi.status, hi.created_at
		 FROM household_invites hi
		 JOIN users iu ON iu.id = hi.inviting_user_id
		 JOIN users tu ON tu.id = hi.invited_user_id
		 WHERE hi.status = 'pending' AND (hi.inviting_user_id = $1 OR hi.invited_user_id = $1)
		 ORDER BY hi.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	sent = []Invite{}
	received = []Invite{}
	for rows.Next() {
		var inv Invite
		if err := rows.Scan(&inv.ID, &inv.HouseholdID, &inv.InvitingUserID, &inv.InvitingEmail, &inv.InvitedUserID, &inv.InvitedEmail, &inv.Status, &inv.CreatedAt); err != nil {
			return nil, nil, err
		}
		if inv.InvitingUserID == userID {
			sent = append(sent, inv)
		} else {
			received = append(received, inv)
		}
	}
	return sent, received, rows.Err()
}

func (s *Service) Cancel(ctx context.Context, userID, inviteID uuid.UUID) error {
	return s.setStatus(ctx, userID, inviteID, "canceled", true)
}

func (s *Service) setStatus(ctx context.Context, userID, inviteID uuid.UUID, status string, mustBeInviter bool) error {
	var invitingUserID, invitedUserID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT inviting_user_id, invited_user_id FROM household_invites WHERE id = $1 AND status = 'pending'`, inviteID).
		Scan(&invitingUserID, &invitedUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if mustBeInviter && invitingUserID != userID {
		return ErrForbidden
	}
	if !mustBeInviter && invitedUserID != userID {
		return ErrForbidden
	}
	_, err = s.pool.Exec(ctx, `UPDATE household_invites SET status = $1, responded_at = now() WHERE id = $2`, status, inviteID)
	return err
}

func (s *Service) Accept(ctx context.Context, userID, inviteID uuid.UUID) (Invite, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback(ctx)

	var invite Invite
	err = tx.QueryRow(ctx,
		`SELECT id, household_id, inviting_user_id, invited_user_id, status
		 FROM household_invites WHERE id = $1 AND status = 'pending' FOR UPDATE`,
		inviteID,
	).Scan(&invite.ID, &invite.HouseholdID, &invite.InvitingUserID, &invite.InvitedUserID, &invite.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invite{}, ErrNotFound
		}
		return Invite{}, err
	}
	if invite.InvitedUserID != userID {
		return Invite{}, ErrForbidden
	}

	var currentHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1 FOR UPDATE`, userID).Scan(&currentHouseholdID); err != nil {
		return Invite{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM households WHERE id = $1 FOR UPDATE`, invite.HouseholdID); err != nil {
		return Invite{}, err
	}

	var inviterStillThere bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM household_members WHERE user_id = $1 AND household_id = $2)`,
		invite.InvitingUserID, invite.HouseholdID,
	).Scan(&inviterStillThere); err != nil {
		return Invite{}, err
	}
	if !inviterStillThere {
		return Invite{}, validationErrorf("the person who invited you is no longer in that household")
	}

	currentSize, err := householdSize(ctx, tx, currentHouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if currentSize > 1 {
		return Invite{}, validationErrorf("you already share a household with someone; leave it before joining another")
	}

	targetSize, err := householdSize(ctx, tx, invite.HouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if targetSize >= maxHouseholdSize {
		return Invite{}, validationErrorf("that household already has %d members", maxHouseholdSize)
	}

	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, invite.HouseholdID, userID); err != nil {
		return Invite{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE household_invites SET status = 'accepted', responded_at = now() WHERE id = $1`, inviteID); err != nil {
		return Invite{}, err
	}
	if err := cancelSentInvites(ctx, tx, userID); err != nil {
		return Invite{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}
	s.disconnect(userID)

	invite.Status = "accepted"
	return invite, nil
}

func cancelSentInvites(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	_, err := tx.Exec(ctx,
		`UPDATE household_invites SET status = 'canceled', responded_at = now()
		 WHERE inviting_user_id = $1 AND status = 'pending'`,
		userID)
	return err
}

func (s *Service) Decline(ctx context.Context, userID, inviteID uuid.UUID) error {
	return s.setStatus(ctx, userID, inviteID, "declined", false)
}

func (s *Service) Leave(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var newHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO households DEFAULT VALUES RETURNING id`).Scan(&newHouseholdID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, newHouseholdID, userID); err != nil {
		return err
	}
	if err := cancelSentInvites(ctx, tx, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.disconnect(userID)
	return nil
}
