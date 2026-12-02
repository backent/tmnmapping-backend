package industry

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
)

// RepositoryIndustryInterface reads and writes the industry list (2026-11-27).
type RepositoryIndustryInterface interface {
	Create(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error)
	// FindAll lists industries by name. status "" lists both active and inactive.
	FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, search string, status string) ([]models.Industry, error)
	CountAll(ctx context.Context, tx *sql.Tx, search string, status string) (int, error)
	FindById(ctx context.Context, tx *sql.Tx, id int) (models.Industry, error)
	// FindByName matches ignoring case. The name must already be normalised.
	FindByName(ctx context.Context, tx *sql.Tx, name string) (models.Industry, error)
	Update(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error)
	Delete(ctx context.Context, tx *sql.Tx, id int) error
}
