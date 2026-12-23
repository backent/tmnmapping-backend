package customer

import (
	"context"
	"database/sql"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositoryCustomerImpl struct{}

func NewRepositoryCustomerImpl() RepositoryCustomerInterface {
	return &RepositoryCustomerImpl{}
}

// A customer is read with its industry's name (2026-11-27: industries are a list,
// and customers.industry_id points into it).
const customerColumns = "c.id, c.code, c.name, COALESCE(c.industry_id, 0), COALESCE(i.name, ''), c.tax_id, c.status, c.created_at, c.updated_at"

var customerFrom = " FROM " + models.CustomerTable + " c LEFT JOIN " + models.IndustryTable + " i ON i.id = c.industry_id"

const customerSearch = " WHERE c.code ILIKE $1 OR c.name ILIKE $1 OR i.name ILIKE $1"

// customerOrderColumns maps each sortable field to its column. "industry" sorts by the
// industry's name.
var customerOrderColumns = map[string]string{
	"id": "c.id", "code": "c.code", "name": "c.name", "industry": "i.name",
	"status": "c.status", "created_at": "c.created_at", "updated_at": "c.updated_at",
}

func customerSafeOrder(orderBy, orderDirection string) (string, string) {
	column, ok := customerOrderColumns[orderBy]
	if !ok {
		column = "c.created_at"
	}
	orderBy = column
	if orderDirection != "ASC" && orderDirection != "DESC" {
		orderDirection = "DESC"
	}

	return orderBy, orderDirection
}

func scanCustomer(rows *sql.Rows) (models.Customer, error) {
	var n models.NullAbleCustomer
	if err := rows.Scan(&n.Id, &n.Code, &n.Name, &n.IndustryId, &n.Industry, &n.TaxId, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return models.Customer{}, err
	}

	return models.NullAbleCustomerToCustomer(n), nil
}

func (r *RepositoryCustomerImpl) Create(ctx context.Context, tx *sql.Tx, customer models.Customer) (models.Customer, error) {
	SQL := "INSERT INTO " + models.CustomerTable +
		" (code, name, industry_id, tax_id, status) VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at, updated_at"
	err := tx.QueryRowContext(ctx, SQL, customer.Code, customer.Name, nullIfZero(customer.IndustryId),
		nullIfEmpty(customer.TaxId), customer.Status).
		Scan(&customer.Id, &customer.CreatedAt, &customer.UpdatedAt)

	return customer, err
}

func (r *RepositoryCustomerImpl) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, search string) ([]models.Customer, error) {
	orderBy, orderDirection = customerSafeOrder(orderBy, orderDirection)

	var rows *sql.Rows
	var err error

	if search != "" {
		SQL := "SELECT " + customerColumns + customerFrom + customerSearch +
			" ORDER BY " + orderBy + " " + orderDirection + ", c.name ASC LIMIT $2 OFFSET $3"
		rows, err = tx.QueryContext(ctx, SQL, "%"+search+"%", take, skip)
	} else {
		SQL := "SELECT " + customerColumns + customerFrom +
			" ORDER BY " + orderBy + " " + orderDirection + ", c.name ASC LIMIT $1 OFFSET $2"
		rows, err = tx.QueryContext(ctx, SQL, take, skip)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Customer
	for rows.Next() {
		item, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func (r *RepositoryCustomerImpl) CountAll(ctx context.Context, tx *sql.Tx, search string) (int, error) {
	var total int
	var err error

	if search != "" {
		SQL := "SELECT COUNT(*)" + customerFrom + customerSearch
		err = tx.QueryRowContext(ctx, SQL, "%"+search+"%").Scan(&total)
	} else {
		err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+models.CustomerTable).Scan(&total)
	}

	return total, err
}

func (r *RepositoryCustomerImpl) FindById(ctx context.Context, tx *sql.Tx, id int) (models.Customer, error) {
	return r.findOne(ctx, tx, "c.id = $1", id)
}

func (r *RepositoryCustomerImpl) FindByCode(ctx context.Context, tx *sql.Tx, code string) (models.Customer, error) {
	return r.findOne(ctx, tx, "c.code = $1", code)
}

func (r *RepositoryCustomerImpl) findOne(ctx context.Context, tx *sql.Tx, where string, arg interface{}) (models.Customer, error) {
	SQL := "SELECT " + customerColumns + customerFrom + " WHERE " + where
	rows, err := tx.QueryContext(ctx, SQL, arg)
	if err != nil {
		return models.Customer{}, err
	}
	defer rows.Close()

	if rows.Next() {
		return scanCustomer(rows)
	}

	return models.Customer{}, sql.ErrNoRows
}

func (r *RepositoryCustomerImpl) Update(ctx context.Context, tx *sql.Tx, customer models.Customer) (models.Customer, error) {
	SQL := "UPDATE " + models.CustomerTable +
		" SET code = $1, name = $2, industry_id = $3, tax_id = $4, status = $5, updated_at = $6 WHERE id = $7 RETURNING updated_at"
	err := tx.QueryRowContext(ctx, SQL, customer.Code, customer.Name, nullIfZero(customer.IndustryId),
		nullIfEmpty(customer.TaxId), customer.Status, time.Now(), customer.Id).Scan(&customer.UpdatedAt)

	return customer, err
}

func (r *RepositoryCustomerImpl) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM "+models.CustomerTable+" WHERE id = $1", id)

	return err
}

// CountBrands backs the "cannot delete a customer that still has brands" guard, so
// the operator gets a readable message instead of a foreign-key violation.
func (r *RepositoryCustomerImpl) CountBrands(ctx context.Context, tx *sql.Tx, customerId int) (int, error) {
	var total int
	err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM "+models.BrandTable+" WHERE customer_id = $1", customerId).Scan(&total)

	return total, err
}

// nullIfEmpty stores "" as NULL, so a customer without a Tax ID has none on record.
func nullIfEmpty(value string) interface{} {
	if value == "" {
		return nil
	}

	return value
}

func nullIfZero(value int) interface{} {
	if value == 0 {
		return nil
	}

	return value
}
