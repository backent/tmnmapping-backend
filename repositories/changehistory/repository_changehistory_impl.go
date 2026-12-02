package changehistory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositoryChangeHistoryImpl struct{}

func NewRepositoryChangeHistoryImpl() RepositoryChangeHistoryInterface {
	return &RepositoryChangeHistoryImpl{}
}

// rowsPerInsert keeps one statement well inside Postgres' 65535-parameter limit: a
// 1,600-row price upload is a handful of statements, not 1,600 round trips.
const rowsPerInsert = 500

func (r *RepositoryChangeHistoryImpl) CreateImportBatch(ctx context.Context, tx *sql.Tx, batch models.ImportBatch) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO `+models.ImportBatchTable+`
		(id, kind, file_name, actor_user_id, actor_role,
		 row_count, created_count, updated_count, unchanged_count)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)`,
		batch.Id, batch.Kind, nullIfEmpty(batch.FileName),
		nullIfZero(int64(batch.ActorUserId)), nullIfEmpty(batch.ActorRole),
		batch.RowCount, batch.CreatedCount, batch.UpdatedCount, batch.UnchangedCount)

	return err
}

func (r *RepositoryChangeHistoryImpl) RecordBuildingPriceChanges(ctx context.Context, tx *sql.Tx, changes []models.BuildingPriceChange) error {
	const columns = 11

	for start := 0; start < len(changes); start += rowsPerInsert {
		end := start + rowsPerInsert
		if end > len(changes) {
			end = len(changes)
		}

		chunk := changes[start:end]
		placeholders := make([]string, 0, len(chunk))
		args := make([]interface{}, 0, len(chunk)*columns)
		for i, c := range chunk {
			placeholders = append(placeholders, rowPlaceholders(i*columns, columns, 7, 8))
			args = append(args,
				nullIfZero(int64(c.BuildingId)), nullIfEmpty(c.IrisCode), c.BuildingName,
				nullIfZero(int64(c.ActorUserId)), nullIfEmpty(c.ActorRole),
				c.Action, c.Source, c.ChangeId, nullIfEmpty(c.BatchId),
				nullablePrice(c.OldPrice), nullablePrice(c.NewPrice))
		}

		SQL := `INSERT INTO ` + models.BuildingPriceChangeTable + `
			(building_id, iris_code, building_name, actor_user_id, actor_role,
			 action, source, change_id, batch_id, old_price, new_price)
			VALUES ` + strings.Join(placeholders, ", ")
		if _, err := tx.ExecContext(ctx, SQL, args...); err != nil {
			return err
		}
	}

	return nil
}

func (r *RepositoryChangeHistoryImpl) RecordSalesPackageChanges(ctx context.Context, tx *sql.Tx, changes []models.SalesPackageChange) error {
	const columns = 12

	for start := 0; start < len(changes); start += rowsPerInsert {
		end := start + rowsPerInsert
		if end > len(changes) {
			end = len(changes)
		}

		chunk := changes[start:end]
		placeholders := make([]string, 0, len(chunk))
		args := make([]interface{}, 0, len(chunk)*columns)
		for i, c := range chunk {
			placeholders = append(placeholders, rowPlaceholders(i*columns, columns, 7, 8))
			args = append(args,
				nullIfZero(int64(c.SalesPackageId)), nullIfEmpty(c.PackageCode), c.PackageName,
				nullIfZero(int64(c.ActorUserId)), nullIfEmpty(c.ActorRole),
				c.Action, c.Source, c.ChangeId, nullIfEmpty(c.BatchId),
				nullIfEmpty(c.Field), nullIfEmpty(c.OldValue), nullIfEmpty(c.NewValue))
		}

		SQL := `INSERT INTO ` + models.SalesPackageChangeTable + `
			(sales_package_id, package_code, package_name, actor_user_id, actor_role,
			 action, source, change_id, batch_id, field, old_value, new_value)
			VALUES ` + strings.Join(placeholders, ", ")
		if _, err := tx.ExecContext(ctx, SQL, args...); err != nil {
			return err
		}
	}

	return nil
}

// rowPlaceholders renders "($1, $2, ...)" for one row, casting the given zero-based
// columns to uuid.
func rowPlaceholders(base int, columns int, uuidColumns ...int) string {
	parts := make([]string, columns)
	for i := 0; i < columns; i++ {
		parts[i] = fmt.Sprintf("$%d", base+i+1)
		for _, u := range uuidColumns {
			if u == i {
				parts[i] += "::uuid"
			}
		}
	}

	return "(" + strings.Join(parts, ", ") + ")"
}

// pageOfSaves selects one page of change ids for an entity, newest save first. The
// rows of a save share created_at (one transaction), so max(id) breaks ties between
// two saves in the same second in the order they were written.
func pageOfSaves(table string, entityColumn string) string {
	return `WITH page AS (
		SELECT change_id, MAX(created_at) AS at, MAX(id) AS last_id
		FROM ` + table + `
		WHERE ` + entityColumn + ` = $1
		GROUP BY change_id
		ORDER BY at DESC, last_id DESC
		LIMIT $2 OFFSET $3)`
}

func (r *RepositoryChangeHistoryImpl) FindBuildingPriceChanges(ctx context.Context, tx *sql.Tx, buildingId int, take int, skip int) ([]models.BuildingPriceChange, error) {
	SQL := pageOfSaves(models.BuildingPriceChangeTable, "building_id") + `
		SELECT c.id, c.building_id, c.iris_code, c.building_name,
			c.actor_user_id, u.name, c.actor_role, c.action, c.source,
			c.change_id, c.batch_id, b.file_name, c.old_price, c.new_price, c.created_at
		FROM ` + models.BuildingPriceChangeTable + ` c
		JOIN page p ON p.change_id = c.change_id
		LEFT JOIN ` + models.UserTable + ` u ON u.id = c.actor_user_id
		LEFT JOIN ` + models.ImportBatchTable + ` b ON b.id = c.batch_id
		WHERE c.building_id = $1
		ORDER BY p.at DESC, p.last_id DESC, c.id ASC`

	rows, err := tx.QueryContext(ctx, SQL, buildingId, take, skip)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	changes := []models.BuildingPriceChange{}
	for rows.Next() {
		var n models.NullAbleBuildingPriceChange
		if err := rows.Scan(&n.Id, &n.BuildingId, &n.IrisCode, &n.BuildingName,
			&n.ActorUserId, &n.ActorName, &n.ActorRole, &n.Action, &n.Source,
			&n.ChangeId, &n.BatchId, &n.FileName, &n.OldPrice, &n.NewPrice, &n.CreatedAt); err != nil {
			return nil, err
		}
		changes = append(changes, models.NullAbleBuildingPriceChangeToChange(n))
	}

	return changes, rows.Err()
}

func (r *RepositoryChangeHistoryImpl) CountBuildingPriceChangeEntries(ctx context.Context, tx *sql.Tx, buildingId int) (int, error) {
	var total int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT change_id) FROM `+
		models.BuildingPriceChangeTable+` WHERE building_id = $1`, buildingId).Scan(&total)

	return total, err
}

func (r *RepositoryChangeHistoryImpl) FindSalesPackageChanges(ctx context.Context, tx *sql.Tx, salesPackageId int, take int, skip int) ([]models.SalesPackageChange, error) {
	SQL := pageOfSaves(models.SalesPackageChangeTable, "sales_package_id") + `
		SELECT c.id, c.sales_package_id, c.package_code, c.package_name,
			c.actor_user_id, u.name, c.actor_role, c.action, c.source,
			c.change_id, c.batch_id, b.file_name, c.field, c.old_value, c.new_value, c.created_at
		FROM ` + models.SalesPackageChangeTable + ` c
		JOIN page p ON p.change_id = c.change_id
		LEFT JOIN ` + models.UserTable + ` u ON u.id = c.actor_user_id
		LEFT JOIN ` + models.ImportBatchTable + ` b ON b.id = c.batch_id
		WHERE c.sales_package_id = $1
		ORDER BY p.at DESC, p.last_id DESC, c.id ASC`

	rows, err := tx.QueryContext(ctx, SQL, salesPackageId, take, skip)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	changes := []models.SalesPackageChange{}
	for rows.Next() {
		var n models.NullAbleSalesPackageChange
		if err := rows.Scan(&n.Id, &n.SalesPackageId, &n.PackageCode, &n.PackageName,
			&n.ActorUserId, &n.ActorName, &n.ActorRole, &n.Action, &n.Source,
			&n.ChangeId, &n.BatchId, &n.FileName, &n.Field, &n.OldValue, &n.NewValue, &n.CreatedAt); err != nil {
			return nil, err
		}
		changes = append(changes, models.NullAbleSalesPackageChangeToChange(n))
	}

	return changes, rows.Err()
}

func (r *RepositoryChangeHistoryImpl) CountSalesPackageChangeEntries(ctx context.Context, tx *sql.Tx, salesPackageId int) (int, error) {
	var total int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT change_id) FROM `+
		models.SalesPackageChangeTable+` WHERE sales_package_id = $1`, salesPackageId).Scan(&total)

	return total, err
}

func nullIfEmpty(v string) interface{} {
	if strings.TrimSpace(v) == "" {
		return nil
	}

	return v
}

func nullIfZero(v int64) interface{} {
	if v == 0 {
		return nil
	}

	return v
}

func nullablePrice(v *int64) interface{} {
	if v == nil {
		return nil
	}

	return *v
}
