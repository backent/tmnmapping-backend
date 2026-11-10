package salesassignment

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
)

// ListFilter narrows the assignment list. Zero values mean "no filter".
type ListFilter struct {
	Search string
	// Status keeps one status: active, inactive or expired.
	Status string
	// SalesUserId limits the list to one PIC's assignments.
	SalesUserId int
	// UsableOn (YYYY-MM-DD) keeps only assignments a quotation may be raised on that
	// day: active, and not expired.
	UsableOn string
}

type RepositorySalesAssignmentInterface interface {
	Create(ctx context.Context, tx *sql.Tx, assignment models.SalesAssignment) (models.SalesAssignment, error)
	FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, filter ListFilter) ([]models.SalesAssignment, error)
	CountAll(ctx context.Context, tx *sql.Tx, filter ListFilter) (int, error)
	FindById(ctx context.Context, tx *sql.Tx, id int) (models.SalesAssignment, error)
	FindByCustomerAndBrand(ctx context.Context, tx *sql.Tx, customerId int, brandId int) (models.SalesAssignment, error)
	Update(ctx context.Context, tx *sql.Tx, assignment models.SalesAssignment) (models.SalesAssignment, error)
	Delete(ctx context.Context, tx *sql.Tx, id int) error
	// RenewExpiry restarts the pair's term when a quotation its PIC owns is approved.
	RenewExpiry(ctx context.Context, tx *sql.Tx, customerId int, brandId int, salesUserId int, today string, expiry string) (bool, error)
	// ExpireDue marks every term that ended before today as expired.
	ExpireDue(ctx context.Context, tx *sql.Tx, today string) (int64, error)
	CountBySalesUser(ctx context.Context, tx *sql.Tx, salesUserId int) (int, error)
}
