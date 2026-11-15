package user

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositoryUserInterface interface {
	Create(ctx context.Context, tx *sql.Tx, user models.User) (models.User, error)
	FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, search string) ([]models.User, error)
	CountAll(ctx context.Context, tx *sql.Tx, search string) (int, error)
	FindById(ctx context.Context, tx *sql.Tx, id int) (models.User, error)
	FindByUsername(ctx context.Context, tx *sql.Tx, username string) (models.User, error)
	Update(ctx context.Context, tx *sql.Tx, user models.User) (models.User, error)
	UpdatePassword(ctx context.Context, tx *sql.Tx, id int, hashedPassword string) error
	Delete(ctx context.Context, tx *sql.Tx, id int) error
	CountByRole(ctx context.Context, tx *sql.Tx, role string) (int, error)
	FindByRole(ctx context.Context, tx *sql.Tx, role string) ([]models.User, error)
	// FindQuotationOwners lists who may hold a brand as its PIC and own its
	// quotations: every user (2026-11-15).
	FindQuotationOwners(ctx context.Context, tx *sql.Tx) ([]models.User, error)
	CanCreateOnBehalfOf(ctx context.Context, tx *sql.Tx, actorUserId int, ownerUserId int) (bool, error)
	// Signatures (2026-11-12): rows are written once and never changed or deleted.
	CreateSignature(ctx context.Context, tx *sql.Tx, signature models.UserSignature) (int, error)
	SetSignature(ctx context.Context, tx *sql.Tx, userId int, signatureId int) error
	FindSignatureById(ctx context.Context, tx *sql.Tx, id int) (models.UserSignature, error)
	CreateLoginLog(ctx context.Context, tx *sql.Tx, userId int, ipAddress string) error
	FindLastLoginByUserId(ctx context.Context, tx *sql.Tx, userId int) (models.UserLoginLog, error)
}
