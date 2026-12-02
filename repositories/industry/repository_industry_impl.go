package industry

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositoryIndustryImpl struct{}

func NewRepositoryIndustryImpl() RepositoryIndustryInterface {
	return &RepositoryIndustryImpl{}
}

// industrySelect carries how many customers and brands use each industry, which the
// list shows and the delete guard reads.
const industrySelect = `SELECT i.id, i.name, i.status,
	(SELECT COUNT(*) FROM customers c WHERE c.industry_id = i.id),
	(SELECT COUNT(*) FROM brands b WHERE b.industry_id = i.id),
	i.created_at, i.updated_at FROM industries i`

func scanIndustry(rows *sql.Rows) (models.Industry, error) {
	var n models.NullAbleIndustry
	if err := rows.Scan(&n.Id, &n.Name, &n.Status, &n.CustomerCount, &n.BrandCount, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return models.Industry{}, err
	}

	return models.NullAbleIndustryToIndustry(n), nil
}

// industryFilter renders the WHERE clause for a search and a status, numbering its
// placeholders from 1.
func industryFilter(search, status string) (string, []interface{}) {
	where := ""
	args := []interface{}{}
	add := func(clause string, arg interface{}) {
		args = append(args, arg)
		if where == "" {
			where = " WHERE "
		} else {
			where += " AND "
		}
		where += clause + strconv.Itoa(len(args))
	}

	if search != "" {
		add("i.name ILIKE $", "%"+search+"%")
	}
	if status != "" {
		add("i.status = $", status)
	}

	return where, args
}

func (r *RepositoryIndustryImpl) Create(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error) {
	SQL := "INSERT INTO " + models.IndustryTable + " (name, status) VALUES ($1, $2) RETURNING id, created_at, updated_at"
	err := tx.QueryRowContext(ctx, SQL, industry.Name, industry.Status).
		Scan(&industry.Id, &industry.CreatedAt, &industry.UpdatedAt)

	return industry, err
}

func (r *RepositoryIndustryImpl) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, search string, status string) ([]models.Industry, error) {
	where, args := industryFilter(search, status)
	n := len(args)
	SQL := industrySelect + where + " ORDER BY lower(i.name) ASC, i.id ASC" +
		" LIMIT $" + strconv.Itoa(n+1) + " OFFSET $" + strconv.Itoa(n+2)

	rows, err := tx.QueryContext(ctx, SQL, append(args, take, skip)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []models.Industry{}
	for rows.Next() {
		item, err := scanIndustry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func (r *RepositoryIndustryImpl) CountAll(ctx context.Context, tx *sql.Tx, search string, status string) (int, error) {
	where, args := industryFilter(search, status)

	var total int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+models.IndustryTable+" i"+where, args...).Scan(&total)

	return total, err
}

func (r *RepositoryIndustryImpl) FindById(ctx context.Context, tx *sql.Tx, id int) (models.Industry, error) {
	return r.findOne(ctx, tx, "i.id = $1", id)
}

func (r *RepositoryIndustryImpl) FindByName(ctx context.Context, tx *sql.Tx, name string) (models.Industry, error) {
	return r.findOne(ctx, tx, "lower(i.name) = lower($1)", name)
}

func (r *RepositoryIndustryImpl) findOne(ctx context.Context, tx *sql.Tx, where string, arg interface{}) (models.Industry, error) {
	rows, err := tx.QueryContext(ctx, industrySelect+" WHERE "+where, arg)
	if err != nil {
		return models.Industry{}, err
	}
	defer rows.Close()

	if rows.Next() {
		return scanIndustry(rows)
	}

	return models.Industry{}, sql.ErrNoRows
}

func (r *RepositoryIndustryImpl) Update(ctx context.Context, tx *sql.Tx, industry models.Industry) (models.Industry, error) {
	SQL := "UPDATE " + models.IndustryTable + " SET name = $1, status = $2, updated_at = $3 WHERE id = $4 RETURNING updated_at"
	err := tx.QueryRowContext(ctx, SQL, industry.Name, industry.Status, time.Now(), industry.Id).Scan(&industry.UpdatedAt)

	return industry, err
}

func (r *RepositoryIndustryImpl) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM "+models.IndustryTable+" WHERE id = $1", id)

	return err
}
