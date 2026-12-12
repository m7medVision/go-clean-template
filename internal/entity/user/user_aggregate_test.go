package user_test

import (
	"testing"
	"time"

	"github.com/m7medvision/go-clean-template/internal/entity"
	userentity "github.com/m7medvision/go-clean-template/internal/entity/user"
	"github.com/stretchr/testify/assert"
)

func createdAt() time.Time { return time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) }
func laterAt() time.Time   { return createdAt().Add(time.Hour) }

const (
	_userID  = "user-1"
	_issuer  = "https://sso.example.com"
	_subject = "sub-1"
)

func TestNewUserAggregateRecordsUserRegisteredAndClaimsItsNames(t *testing.T) {
	t.Parallel()

	user, claims := userentity.NewUserAggregate(_userID, "jo", "jo@example.com", "hash", createdAt())

	assert.Equal(t, []entity.Event{userentity.UserRegistered{
		UserID: _userID, Username: "jo", Email: "jo@example.com", PasswordHash: "hash", At: createdAt(),
	}}, user.Pending())
	assert.Equal(t, "user-"+_userID, user.StreamID())
	assert.ElementsMatch(t, []entity.Claim{
		{Scope: userentity.ClaimUserEmail, Value: "jo@example.com", Owner: _userID, Taken: userentity.ErrUserAlreadyExists},
		{Scope: userentity.ClaimUserUsername, Value: "jo", Owner: _userID, Taken: userentity.ErrUserAlreadyExists},
	}, claims)
}

func TestNewOIDCUserAggregateHasNoPasswordAndClaimsItsIdentity(t *testing.T) {
	t.Parallel()

	user, claims := userentity.NewOIDCUserAggregate(_userID, "jo", "jo@example.com", _issuer, _subject, createdAt())

	assert.Equal(t, []entity.Event{userentity.UserRegisteredViaOIDC{
		UserID: _userID, Username: "jo", Email: "jo@example.com", Issuer: _issuer, Subject: _subject, At: createdAt(),
	}}, user.Pending())
	assert.Equal(t, []entity.Claim{
		{
			Scope: userentity.ClaimOIDCIdentity, Value: userentity.OIDCIdentity(_issuer, _subject), Owner: _userID,
			Taken: userentity.ErrOIDCIdentityTaken,
		},
		{Scope: userentity.ClaimUserEmail, Value: "jo@example.com", Owner: _userID, Taken: userentity.ErrAccountConflict},
		{Scope: userentity.ClaimUserUsername, Value: "jo", Owner: _userID, Taken: userentity.ErrAccountConflict},
	}, claims, "the identity first, so a racing first sign-in reads as the identity taken")
}

func TestImportUserAggregateRecordsTheRowAndItsIdentities(t *testing.T) {
	t.Parallel()

	row := userentity.User{
		ID: _userID, Username: "jo", Email: "jo@example.com", PasswordHash: "hash", CreatedAt: createdAt(), UpdatedAt: laterAt(),
	}
	identities := []userentity.UserIdentity{{Issuer: _issuer, Subject: _subject, CreatedAt: laterAt()}}

	user, claims := userentity.ImportUserAggregate(&row, identities)

	assert.Equal(t, []entity.Event{userentity.UserImported{
		UserID: _userID, Username: "jo", Email: "jo@example.com", PasswordHash: "hash",
		CreatedAt: createdAt(), UpdatedAt: laterAt(), Identities: identities,
	}}, user.Pending())
	assert.ElementsMatch(t, []entity.Claim{
		{Scope: userentity.ClaimUserEmail, Value: "jo@example.com", Owner: _userID, Taken: userentity.ErrUserAlreadyExists},
		{Scope: userentity.ClaimUserUsername, Value: "jo", Owner: _userID, Taken: userentity.ErrUserAlreadyExists},
		{
			Scope: userentity.ClaimOIDCIdentity, Value: userentity.OIDCIdentity(_issuer, _subject), Owner: _userID,
			Taken: userentity.ErrOIDCIdentityTaken,
		},
	}, claims)
}
