package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestRepo(secret string) *RepositoryAuthJWTImpl {
	return &RepositoryAuthJWTImpl{secretKeys: []byte(secret), defaultDuration: time.Hour}
}

// A malformed token used to come back from jwt.Parse as nil and panic on
// token.Claims, which the router turned into a 500 instead of a 401.
func TestValidate_EmptyStringIsInvalid(t *testing.T) {
	repo := newTestRepo("secret")

	assert.NotPanics(t, func() {
		id, ok := repo.Validate("")
		assert.False(t, ok)
		assert.Equal(t, 0, id)
	})
}

func TestValidate_GarbageStringIsInvalid(t *testing.T) {
	repo := newTestRepo("secret")

	for _, garbage := range []string{"not-a-jwt", "a.b.c", "Bearer ", "Bearer abc", "...."} {
		t.Run(garbage, func(t *testing.T) {
			assert.NotPanics(t, func() {
				id, ok := repo.Validate(garbage)
				assert.False(t, ok)
				assert.Equal(t, 0, id)
			})
		})
	}
}

func TestValidate_TokenSignedWithDifferentSecretIsInvalid(t *testing.T) {
	token, err := newTestRepo("other-secret").Issue("42", time.Hour)
	require.NoError(t, err)

	id, ok := newTestRepo("secret").Validate(token)

	assert.False(t, ok)
	assert.Equal(t, 0, id)
}

func TestValidate_ExpiredTokenIsInvalid(t *testing.T) {
	repo := newTestRepo("secret")
	token, err := repo.Issue("42", -time.Minute)
	require.NoError(t, err)

	id, ok := repo.Validate(token)

	assert.False(t, ok)
	assert.Equal(t, 0, id)
}

func TestValidate_NonHMACAlgorithmIsInvalid(t *testing.T) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{Issuer: "42"}).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	id, ok := newTestRepo("secret").Validate(token)

	assert.False(t, ok)
	assert.Equal(t, 0, id)
}

func TestValidate_ValidTokenReturnsUserId(t *testing.T) {
	repo := newTestRepo("secret")
	token, err := repo.Issue("42", time.Hour)
	require.NoError(t, err)

	id, ok := repo.Validate(token)

	assert.True(t, ok)
	assert.Equal(t, 42, id)
}
