package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidEmail        = errors.New("invalid email address")
	ErrPasswordTooShort    = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong     = errors.New("password must be at most 72 bytes")
	ErrEmailTaken          = errors.New("email is already registered")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrRefreshTokenInvalid = errors.New("refresh token is invalid, expired, or revoked")
)

const minPasswordLength = 8

// maxPasswordBytes is bcrypt's input limit; it rejects anything longer rather
// than truncating, so a longer password has to be refused up front.
const maxPasswordBytes = 72

// emailPattern is a deliberately permissive sanity check, not full RFC 5322
// validation — the only thing that actually proves an address works is
// sending mail to it.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type User struct {
	ID        uuid.UUID
	Email     string
	CreatedAt time.Time
}

type AuthResult struct {
	User                  User
	AccessToken           string
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}

type Service struct {
	pool            *pgxpool.Pool
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	disconnector    SessionDisconnector
}

func NewService(pool *pgxpool.Pool, jwtSecret []byte, accessTokenTTL, refreshTokenTTL time.Duration) *Service {
	return &Service{
		pool:            pool,
		jwtSecret:       jwtSecret,
		accessTokenTTL:  accessTokenTTL,
		refreshTokenTTL: refreshTokenTTL,
	}
}

// NormalizeEmail is the one canonical form of an address: trimmed and
// lowercased. Everything that stores or looks up users.email goes through it
// (the database also enforces lowercase), so the same mailbox can't become two
// accounts.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *Service) Signup(ctx context.Context, email, password, userAgent string) (AuthResult, error) {
	email = NormalizeEmail(email)
	if !emailPattern.MatchString(email) {
		return AuthResult{}, ErrInvalidEmail
	}
	if len(password) < minPasswordLength {
		return AuthResult{}, ErrPasswordTooShort
	}
	if len(password) > maxPasswordBytes {
		return AuthResult{}, ErrPasswordTooLong
	}

	passwordHash, err := HashPassword(password)
	if err != nil {
		return AuthResult{}, err
	}

	var user User
	err = s.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email, created_at`,
		email, passwordHash,
	).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return AuthResult{}, ErrEmailTaken
		}
		return AuthResult{}, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) Login(ctx context.Context, email, password, userAgent string) (AuthResult, error) {
	email = NormalizeEmail(email)
	var user User
	var passwordHash string
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, created_at, password_hash FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.Email, &user.CreatedAt, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, err
	}

	if err := CheckPassword(passwordHash, password); err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	return s.issueTokens(ctx, user, userAgent)
}

// RefreshAccessToken exchanges a valid, unexpired, unrevoked refresh token
// for a new access token. The refresh token itself is left as-is — the
// client keeps using it until it expires or the user logs out.
func (s *Service) RefreshAccessToken(ctx context.Context, refreshToken string) (string, error) {
	userID, err := s.userIDForActiveRefreshToken(ctx, refreshToken)
	if err != nil {
		return "", err
	}

	return GenerateAccessToken(s.jwtSecret, userID, s.accessTokenTTL)
}

func (s *Service) userIDForActiveRefreshToken(ctx context.Context, refreshToken string) (uuid.UUID, error) {
	var userID uuid.UUID
	err := s.pool.QueryRow(ctx,
		`SELECT user_id FROM refresh_tokens
		 WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`,
		HashRefreshToken(refreshToken),
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.UUID{}, ErrRefreshTokenInvalid
		}
		return uuid.UUID{}, err
	}
	return userID, nil
}

// Logout revokes the one refresh_tokens row matching refreshToken. An
// unrecognized token is a no-op — a stale or already-cleared cookie should
// still let the client complete a logout.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE token_hash = $1 AND revoked_at IS NULL`,
		HashRefreshToken(refreshToken),
	)
	return err
}

// LogoutAll revokes every refresh_tokens row belonging to the user
// identified by refreshToken, ending every session for that account.
func (s *Service) LogoutAll(ctx context.Context, refreshToken string) error {
	userID, err := s.userIDForActiveRefreshToken(ctx, refreshToken)
	if err != nil {
		return err
	}

	_, err = s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL`,
		userID,
	)
	return err
}

// issueTokens creates a new refresh_tokens row for user and pairs it with a
// freshly signed access token. Shared by Signup and Login since both end a
// successful auth flow the same way.
func (s *Service) issueTokens(ctx context.Context, user User, userAgent string) (AuthResult, error) {
	refreshToken, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return AuthResult{}, err
	}
	refreshExpiresAt := time.Now().Add(s.refreshTokenTTL)

	_, err = s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at, user_agent) VALUES ($1, $2, $3, $4)`,
		user.ID, refreshHash, refreshExpiresAt, nullIfEmpty(userAgent),
	)
	if err != nil {
		return AuthResult{}, err
	}

	accessToken, err := GenerateAccessToken(s.jwtSecret, user.ID, s.accessTokenTTL)
	if err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User:                  user,
		AccessToken:           accessToken,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: refreshExpiresAt,
	}, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
