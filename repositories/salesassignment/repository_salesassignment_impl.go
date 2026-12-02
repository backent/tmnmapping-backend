package salesassignment

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositorySalesAssignmentImpl struct{}

func NewRepositorySalesAssignmentImpl() RepositorySalesAssignmentInterface {
	return &RepositorySalesAssignmentImpl{}
}

// Assignments are only ever useful with all three sides resolved, so every read
// joins customer, brand and the sales user. The dates are read as YYYY-MM-DD: the
// driver scans a DATE as a midnight-UTC timestamp, which no date comparison or form
// field expects.
var assignmentSelect = `SELECT a.id, a.customer_id, c.code, c.name, a.brand_id, b.code, b.name,
	a.sales_user_id, u.username, u.name, a.status,
	COALESCE(to_char(a.registration_date, 'YYYY-MM-DD'), ''),
	COALESCE(to_char(a.expiry_date, 'YYYY-MM-DD'), ''),
	a.expired_at, a.created_at, a.updated_at
	FROM ` + models.SalesAssignmentTable + ` a
	JOIN ` + models.CustomerTable + ` c ON c.id = a.customer_id
	JOIN ` + models.BrandTable + ` b ON b.id = a.brand_id
	JOIN ` + models.UserTable + ` u ON u.id = a.sales_user_id`

var assignmentAllowedOrderBy = map[string]string{
	"id": "a.id", "status": "a.status", "created_at": "a.created_at",
	"updated_at": "a.updated_at", "customer_name": "c.name", "brand_name": "b.name",
	"sales_name": "u.name", "registration_date": "a.registration_date",
	"expiry_date": "a.expiry_date",
}

func assignmentSafeOrder(orderBy, orderDirection string) (string, string) {
	column, ok := assignmentAllowedOrderBy[orderBy]
	if !ok {
		column = "a.created_at"
	}
	if orderDirection != "ASC" && orderDirection != "DESC" {
		orderDirection = "DESC"
	}

	return column, orderDirection
}

// buildWhere turns a filter into a WHERE clause whose placeholders start at $1,
// returning the arguments in order.
func buildWhere(filter ListFilter) (string, []interface{}) {
	var clauses []string
	var args []interface{}
	next := func(value interface{}) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}

	if filter.Search != "" {
		p := next("%" + filter.Search + "%")
		clauses = append(clauses, "(c.code ILIKE "+p+" OR c.name ILIKE "+p+" OR b.code ILIKE "+p+
			" OR b.name ILIKE "+p+" OR u.username ILIKE "+p+" OR u.name ILIKE "+p+")")
	}
	if filter.Status != "" {
		clauses = append(clauses, "a.status = "+next(filter.Status))
	}
	if filter.SalesUserId > 0 {
		clauses = append(clauses, "a.sales_user_id = "+next(filter.SalesUserId))
	}
	if filter.UsableOn != "" {
		clauses = append(clauses, "a.status = '"+models.StatusActive+"'"+
			" AND a.expiry_date >= "+next(filter.UsableOn)+"::date")
	}

	if len(clauses) == 0 {
		return "", args
	}

	return " WHERE " + strings.Join(clauses, " AND "), args
}

func scanAssignment(rows *sql.Rows) (models.SalesAssignment, error) {
	var n models.NullAbleSalesAssignment
	err := rows.Scan(&n.Id, &n.CustomerId, &n.CustomerCode, &n.CustomerName,
		&n.BrandId, &n.BrandCode, &n.BrandName, &n.SalesUserId, &n.SalesUsername,
		&n.SalesName, &n.Status, &n.RegistrationDate, &n.ExpiryDate, &n.ExpiredAt, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return models.SalesAssignment{}, err
	}

	return models.NullAbleSalesAssignmentToSalesAssignment(n), nil
}

func (r *RepositorySalesAssignmentImpl) Create(ctx context.Context, tx *sql.Tx, a models.SalesAssignment) (models.SalesAssignment, error) {
	SQL := "INSERT INTO " + models.SalesAssignmentTable +
		" (customer_id, brand_id, sales_user_id, status, registration_date, expiry_date)" +
		" VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at, updated_at"
	err := tx.QueryRowContext(ctx, SQL, a.CustomerId, a.BrandId, a.SalesUserId, a.Status,
		nullIfEmpty(a.RegistrationDate), nullIfEmpty(a.ExpiryDate)).
		Scan(&a.Id, &a.CreatedAt, &a.UpdatedAt)

	return a, err
}

func (r *RepositorySalesAssignmentImpl) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, filter ListFilter) ([]models.SalesAssignment, error) {
	column, direction := assignmentSafeOrder(orderBy, orderDirection)

	where, args := buildWhere(filter)
	n := len(args)
	SQL := assignmentSelect + where + " ORDER BY " + column + " " + direction +
		", c.name ASC LIMIT $" + strconv.Itoa(n+1) + " OFFSET $" + strconv.Itoa(n+2)

	rows, err := tx.QueryContext(ctx, SQL, append(args, take, skip)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.SalesAssignment
	for rows.Next() {
		item, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func (r *RepositorySalesAssignmentImpl) CountAll(ctx context.Context, tx *sql.Tx, filter ListFilter) (int, error) {
	where, args := buildWhere(filter)
	SQL := "SELECT COUNT(*) FROM " + models.SalesAssignmentTable + " a" +
		" JOIN " + models.CustomerTable + " c ON c.id = a.customer_id" +
		" JOIN " + models.BrandTable + " b ON b.id = a.brand_id" +
		" JOIN " + models.UserTable + " u ON u.id = a.sales_user_id" + where

	var total int
	err := tx.QueryRowContext(ctx, SQL, args...).Scan(&total)

	return total, err
}

func (r *RepositorySalesAssignmentImpl) FindById(ctx context.Context, tx *sql.Tx, id int) (models.SalesAssignment, error) {
	rows, err := tx.QueryContext(ctx, assignmentSelect+" WHERE a.id = $1", id)
	if err != nil {
		return models.SalesAssignment{}, err
	}
	defer rows.Close()

	if rows.Next() {
		return scanAssignment(rows)
	}

	return models.SalesAssignment{}, sql.ErrNoRows
}

// FindByCustomerAndBrand returns the pair's live assignment. Expired rows are history
// and never returned here; the partial unique index allows at most one live row.
func (r *RepositorySalesAssignmentImpl) FindByCustomerAndBrand(ctx context.Context, tx *sql.Tx, customerId int, brandId int) (models.SalesAssignment, error) {
	rows, err := tx.QueryContext(ctx,
		assignmentSelect+" WHERE a.customer_id = $1 AND a.brand_id = $2 AND a.status <> '"+
			models.AssignmentStatusExpired+"'", customerId, brandId)
	if err != nil {
		return models.SalesAssignment{}, err
	}
	defer rows.Close()

	if rows.Next() {
		return scanAssignment(rows)
	}

	return models.SalesAssignment{}, sql.ErrNoRows
}

func (r *RepositorySalesAssignmentImpl) Update(ctx context.Context, tx *sql.Tx, a models.SalesAssignment) (models.SalesAssignment, error) {
	SQL := "UPDATE " + models.SalesAssignmentTable +
		" SET customer_id = $1, brand_id = $2, sales_user_id = $3, status = $4," +
		" registration_date = $5, expiry_date = $6, updated_at = $7 WHERE id = $8 RETURNING updated_at"
	err := tx.QueryRowContext(ctx, SQL, a.CustomerId, a.BrandId, a.SalesUserId, a.Status,
		nullIfEmpty(a.RegistrationDate), nullIfEmpty(a.ExpiryDate), time.Now(), a.Id).
		Scan(&a.UpdatedAt)

	return a, err
}

func (r *RepositorySalesAssignmentImpl) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM "+models.SalesAssignmentTable+" WHERE id = $1", id)

	return err
}

// RenewExpiry restarts the term of the pair's live assignment, but only while the
// given user is still its PIC and the term has not already ended: an expired term is
// history, and an approval for a brand that has since been reassigned renews nothing.
// GREATEST keeps a later expiry rather than shortening it. It returns whether a row
// was renewed.
func (r *RepositorySalesAssignmentImpl) RenewExpiry(ctx context.Context, tx *sql.Tx, customerId int, brandId int, salesUserId int, today string, expiry string) (bool, error) {
	result, err := tx.ExecContext(ctx,
		"UPDATE "+models.SalesAssignmentTable+
			" SET expiry_date = GREATEST(expiry_date, $1::date), updated_at = $2"+
			" WHERE customer_id = $3 AND brand_id = $4 AND sales_user_id = $5"+
			" AND status <> '"+models.AssignmentStatusExpired+"' AND expiry_date >= $6::date",
		expiry, time.Now(), customerId, brandId, salesUserId, today)
	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()

	return affected > 0, err
}

// ExpireDue marks every term that ended before `today` as expired, and returns how
// many it marked. Running it twice in a day marks nothing the second time.
func (r *RepositorySalesAssignmentImpl) ExpireDue(ctx context.Context, tx *sql.Tx, today string) (int64, error) {
	result, err := tx.ExecContext(ctx,
		"UPDATE "+models.SalesAssignmentTable+
			" SET status = '"+models.AssignmentStatusExpired+"', expired_at = $1, updated_at = $1"+
			" WHERE status <> '"+models.AssignmentStatusExpired+"' AND expiry_date < $2::date",
		time.Now(), today)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// CountBySalesUser backs the guard that stops a user being deleted while they still
// hold accounts. The FK is ON DELETE RESTRICT, so without this the operator would
// see a 500 instead of a readable message.
func (r *RepositorySalesAssignmentImpl) CountBySalesUser(ctx context.Context, tx *sql.Tx, salesUserId int) (int, error) {
	var total int
	err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM "+models.SalesAssignmentTable+" WHERE sales_user_id = $1",
		salesUserId).Scan(&total)

	return total, err
}

// nullIfEmpty keeps optional DATE columns NULL rather than "", which Postgres rejects.
func nullIfEmpty(value string) interface{} {
	if value == "" {
		return nil
	}

	return value
}
