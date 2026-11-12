package user

import (
	"context"
	"database/sql"
	"errors"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	webUser "github.com/malikabdulaziz/tmn-backend/web/user"
)

// UploadSignature stores a new signature image for a user and makes it current.
// actorId is the signer themself, or an admin uploading on their behalf; it is
// recorded on the image.
func (s *ServiceUserImpl) UploadSignature(ctx context.Context, userId int, content []byte, actorId int) webUser.SignatureResponse {
	if len(content) == 0 {
		panic(exceptions.NewBadRequestError("no signature image was sent"))
	}
	if len(content) > MaxSignatureUploadBytes {
		panic(exceptions.NewBadRequestError("the signature image must be 2 MB or smaller"))
	}

	processed, width, height, err := ProcessSignature(content)
	if err != nil {
		if errors.Is(err, ErrSignatureNotAnImage) || errors.Is(err, ErrSignatureTooLarge) || errors.Is(err, ErrSignatureBlank) {
			panic(exceptions.NewBadRequestError(err.Error()))
		}
		helpers.PanicIfError(err)
	}

	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	s.mustFindUser(ctx, tx, userId)

	signatureId, err := s.RepositoryUserInterface.CreateSignature(ctx, tx, models.UserSignature{
		UserId: userId, Content: processed, ContentType: "image/png",
		Width: width, Height: height, UploadedByUserId: actorId,
	})
	helpers.PanicIfError(err)
	helpers.PanicIfError(s.RepositoryUserInterface.SetSignature(ctx, tx, userId, signatureId))

	return webUser.SignatureResponse{UserId: userId, HasSignature: true, Width: width, Height: height}
}

// RemoveSignature clears a user's current signature. The image stays stored, because
// quotations already approved with it still print it.
func (s *ServiceUserImpl) RemoveSignature(ctx context.Context, userId int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	s.mustFindUser(ctx, tx, userId)
	helpers.PanicIfError(s.RepositoryUserInterface.SetSignature(ctx, tx, userId, 0))
}

// SignatureImage returns the user's current signature.
func (s *ServiceUserImpl) SignatureImage(ctx context.Context, userId int) []byte {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	user := s.mustFindUser(ctx, tx, userId)
	if !user.HasSignature() {
		panic(exceptions.NewNotFoundError("this user has no signature"))
	}

	signature, err := s.RepositoryUserInterface.FindSignatureById(ctx, tx, user.SignatureId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("this user has no signature"))
	}
	helpers.PanicIfError(err)

	return signature.Content
}

func (s *ServiceUserImpl) mustFindUser(ctx context.Context, tx *sql.Tx, userId int) models.User {
	user, err := s.RepositoryUserInterface.FindById(ctx, tx, userId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("user not found"))
	}
	helpers.PanicIfError(err)

	return user
}
