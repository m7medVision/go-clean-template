package user

import (
	"fmt"
	"net/mail"
	"time"
	"unicode/utf8"

	"github.com/m7medvision/go-clean-template/internal/entity"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserNotFound      = entity.NewError(entity.KindNotFound, "That account could not be found. Sign in again.")
	ErrUserAlreadyExists = entity.NewError(entity.KindExists, "An account with this email or username already exists.")
	// ErrOIDCIdentityTaken is a first SSO sign-in of an identity another sign-in has just created a
	// user for: the race's loser signs in to the winner's user.
	ErrOIDCIdentityTaken  = entity.NewError(entity.KindExists, "An account with this email or username already exists.")
	ErrInvalidCredentials = entity.NewError(entity.KindUnauthenticated, "That email or password is wrong.")
	ErrInvalidUsername    = entity.NewError(entity.KindInvalid, fmt.Sprintf("username must be %d–%d characters", MinUsernameLen, MaxUsernameLen))
	ErrInvalidEmail       = entity.NewError(entity.KindInvalid, "email must be an address such as name@example.com")
	ErrWeakPassword       = entity.NewError(entity.KindInvalid, fmt.Sprintf("password must be at least %d characters", MinPasswordLen))
	// ErrOIDCDisabled is an SSO request to an app with no OpenID Connect provider configured.
	ErrOIDCDisabled = entity.NewError(entity.KindNotFound, "SSO sign-in is not configured. Sign in with email and password.")
	// ErrOIDCUnavailable is an SSO sign-in while the OpenID Connect provider cannot be reached.
	ErrOIDCUnavailable = entity.NewError(entity.KindUpstream, "SSO sign-in is unavailable right now. Try again later.")
	// ErrOIDCCeremonyInvalid is an SSO sign-in that cannot complete: a bad, expired or replayed
	// state token, code or ID token, or an ID token without an email.
	ErrOIDCCeremonyInvalid = entity.NewError(entity.KindUnauthenticated, "This SSO sign-in could not be completed. Start again from the sign-in page.")
	// ErrAccountConflict is an SSO sign-in whose email or username already belongs to another account.
	// Accounts are never linked by email, so the sign-in is refused.
	ErrAccountConflict = entity.NewError(entity.KindExists,
		"An account with this email or username already exists. Sign in with it instead.")
)

const (
	// MinUsernameLen and MaxUsernameLen bound a username a user signs up with, in characters.
	MinUsernameLen = 3
	MaxUsernameLen = 255
	// MinPasswordLen is the shortest password a user may sign up with, in characters.
	MinPasswordLen = 6
)

// ValidateSignUp refuses a username outside MinUsernameLen–MaxUsernameLen, an email that is not a
// bare address, and a password shorter than MinPasswordLen.
func ValidateSignUp(username, email, password string) error {
	if n := utf8.RuneCountInString(username); n < MinUsernameLen || n > MaxUsernameLen {
		return ErrInvalidUsername
	}

	if addr, err := mail.ParseAddress(email); err != nil || addr.Name != "" || addr.Address != email {
		return ErrInvalidEmail
	}

	if utf8.RuneCountInString(password) < MinPasswordLen {
		return ErrWeakPassword
	}

	return nil
}

type User struct {
	ID           string    `json:"id"         example:"550e8400-e29b-41d4-a716-446655440000"`
	Username     string    `json:"username"    example:"johndoe"`
	Email        string    `json:"email"       example:"john@example.com"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"  example:"2026-01-01T00:00:00Z"`
	UpdatedAt    time.Time `json:"updated_at"  example:"2026-01-01T00:00:00Z"`
}

// SSOIdentity is who signed in at an OpenID Connect provider: the identity (issuer and subject),
// the email and username a first sign-in creates the user with, and the app roles the provider's
// claims map to.
type SSOIdentity struct {
	Issuer   string
	Subject  string
	Email    string
	Username string
	Roles    []entity.Role
}

// HashPassword is the bcrypt hash a user's password is stored as.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("bcrypt.GenerateFromPassword: %w", err)
	}

	return string(hash), nil
}

// PasswordMatches reports whether password is u's. A user with no password, created by an SSO
// sign-in, has none to match.
func (u *User) PasswordMatches(password string) bool {
	return u.PasswordHash != "" && bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) == nil
}
