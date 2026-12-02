package user_test

import (
	"bytes"
	"context"
	"database/sql"
	"image/png"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	serviceUser "github.com/malikabdulaziz/tmn-backend/services/user"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Signatures (2026-11-12).

func TestUploadSignature_StoresANewImageAndMakesItCurrent(t *testing.T) {
	svc, repoUser, assertMock := commitExpected(t)

	repoUser.On("FindById", mock.Anything, mock.Anything, 22).Return(models.User{Id: 22, Role: models.RoleCEO}, nil)
	repoUser.On("CreateSignature", mock.Anything, mock.Anything, mock.MatchedBy(func(s models.UserSignature) bool {
		_, err := png.Decode(bytes.NewReader(s.Content))
		return s.UserId == 22 && s.UploadedByUserId == 1 && s.ContentType == "image/png" &&
			s.Width == 200 && s.Height == 40 && err == nil
	})).Return(41, nil).Once()
	repoUser.On("SetSignature", mock.Anything, mock.Anything, 22, 41).Return(nil).Once()

	// An admin (user 1) uploading for the CEO (user 22).
	resp := svc.UploadSignature(context.Background(), 22, scan(t, 400, 200, 100, 50, 299, 89, encodePNG), 1)

	assert.True(t, resp.HasSignature)
	assert.Equal(t, 200, resp.Width)
	repoUser.AssertExpectations(t)
	assertMock()
}

// An invalid image is refused before anything touches the database.
func TestUploadSignature_RefusesAnInvalidImage(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoUser := &mocks.MockRepositoryUser{}
	svc := serviceUser.NewServiceUserImpl(db, repoUser, &mocks.MockRepositorySalesAssignment{}, &mocks.MockRepositoryQuotation{})

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(serviceUser.ErrSignatureNotAnImage.Error()),
		func() { svc.UploadSignature(context.Background(), 22, []byte("not an image"), 22) })

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("no signature image was sent"),
		func() { svc.UploadSignature(context.Background(), 22, nil, 22) })

	repoUser.AssertNotCalled(t, "CreateSignature", mock.Anything, mock.Anything, mock.Anything)
	require.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestUploadSignature_UnknownUser(t *testing.T) {
	svc, repoUser, assertMock := rollbackExpected(t)

	repoUser.On("FindById", mock.Anything, mock.Anything, 99).Return(models.User{}, sql.ErrNoRows)

	assert.PanicsWithValue(t, exceptions.NewNotFoundError("user not found"), func() {
		svc.UploadSignature(context.Background(), 99, scan(t, 40, 40, 5, 5, 20, 20, encodePNG), 1)
	})
	assertMock()
}

// Removing only clears the pointer; the image stays for quotations signed with it.
func TestRemoveSignature_ClearsThePointerOnly(t *testing.T) {
	svc, repoUser, assertMock := commitExpected(t)

	repoUser.On("FindById", mock.Anything, mock.Anything, 22).Return(models.User{Id: 22, SignatureId: 41}, nil)
	repoUser.On("SetSignature", mock.Anything, mock.Anything, 22, 0).Return(nil).Once()

	svc.RemoveSignature(context.Background(), 22)

	repoUser.AssertExpectations(t)
	assertMock()
}

func TestSignatureImage_ReturnsTheCurrentSignature(t *testing.T) {
	svc, repoUser, assertMock := commitExpected(t)

	repoUser.On("FindById", mock.Anything, mock.Anything, 22).Return(models.User{Id: 22, SignatureId: 41}, nil)
	repoUser.On("FindSignatureById", mock.Anything, mock.Anything, 41).
		Return(models.UserSignature{Id: 41, Content: []byte("png")}, nil)

	assert.Equal(t, []byte("png"), svc.SignatureImage(context.Background(), 22))
	assertMock()
}

func TestSignatureImage_NotFoundWithoutOne(t *testing.T) {
	svc, repoUser, assertMock := rollbackExpected(t)

	repoUser.On("FindById", mock.Anything, mock.Anything, 22).Return(models.User{Id: 22}, nil)

	assert.PanicsWithValue(t, exceptions.NewNotFoundError("this user has no signature"), func() {
		svc.SignatureImage(context.Background(), 22)
	})
	assertMock()
}

// The job title is saved trimmed and comes back with whether a signature is set.
func TestUpdate_SavesTheJobTitle(t *testing.T) {
	svc, repoUser, assertMock := commitExpected(t)

	existing := models.User{Id: 22, Username: "ceo", Name: "Thomas", Role: models.RoleCEO, SignatureId: 41}
	repoUser.On("FindById", mock.Anything, mock.Anything, 22).Return(existing, nil)
	repoUser.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(u models.User) bool {
		return u.JobTitle == "Chief Executive Officer"
	})).Return(func() models.User {
		u := existing
		u.JobTitle = "Chief Executive Officer"
		return u
	}(), nil)

	request := validUpdateRequest()
	request.Username, request.Name, request.Role = existing.Username, existing.Name, existing.Role
	request.JobTitle = "  Chief Executive Officer  "
	resp := svc.Update(context.Background(), request, 22, 1)

	assert.Equal(t, "Chief Executive Officer", resp.JobTitle)
	assert.True(t, resp.HasSignature)
	assertMock()
}
