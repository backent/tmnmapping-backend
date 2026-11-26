package salespackage

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositorySalesPackageImpl struct{}

func NewRepositorySalesPackageImpl() RepositorySalesPackageInterface {
	return &RepositorySalesPackageImpl{}
}

// allowed order columns and directions to avoid SQL injection
var allowedOrderBy = map[string]bool{"id": true, "name": true, "created_at": true, "updated_at": true}
var allowedOrderDir = map[string]bool{"ASC": true, "DESC": true}

func safeOrder(orderBy, orderDirection string) (string, string) {
	if !allowedOrderBy[orderBy] {
		orderBy = "created_at"
	}
	if !allowedOrderDir[orderDirection] {
		orderDirection = "DESC"
	}
	return orderBy, orderDirection
}

// Create inserts a new sales package and its building links
func (r *RepositorySalesPackageImpl) Create(ctx context.Context, tx *sql.Tx, pkg models.SalesPackage, buildingIds []int) (models.SalesPackage, error) {
	SQL := `INSERT INTO ` + models.SalesPackageTable + ` (package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, created_at, updated_at`
	err := tx.QueryRowContext(ctx, SQL, pkg.PackageCode, pkg.Name, pkg.Description, pkg.Status,
		pkg.ScreenCount, pkg.Traffic, pkg.Impressions, pkg.PriceIdrPerWeek).Scan(&pkg.Id, &pkg.CreatedAt, &pkg.UpdatedAt)
	if err != nil {
		return models.SalesPackage{}, err
	}
	if err := r.createBuildingLinks(ctx, tx, pkg.Id, buildingIds); err != nil {
		return models.SalesPackage{}, err
	}
	// Load building refs for response
	buildings, err := r.findBuildingRefsBySalesPackageId(ctx, tx, pkg.Id)
	if err != nil {
		return models.SalesPackage{}, err
	}
	pkg.Buildings = buildings
	return pkg, nil
}

// FindAll retrieves all sales packages with pagination and ordering; loads building refs per package
func (r *RepositorySalesPackageImpl) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string) ([]models.SalesPackage, error) {
	orderBy, orderDirection = safeOrder(orderBy, orderDirection)
	SQL := `SELECT id, package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week, created_at, updated_at FROM ` + models.SalesPackageTable + `
		ORDER BY ` + orderBy + ` ` + orderDirection + `, name ASC LIMIT $1 OFFSET $2`
	rows, err := tx.QueryContext(ctx, SQL, take, skip)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var packages []models.SalesPackage
	var ids []int
	for rows.Next() {
		var n models.NullAbleSalesPackage
		if err := rows.Scan(&n.Id, &n.PackageCode, &n.Name, &n.Description, &n.Status, &n.ScreenCount, &n.Traffic, &n.Impressions, &n.PriceIdrPerWeek, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		pkg := models.NullAbleSalesPackageToSalesPackage(n)
		ids = append(ids, pkg.Id)
		packages = append(packages, pkg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return packages, nil
	}
	refsMap, err := r.findBuildingRefsBySalesPackageIds(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range packages {
		packages[i].Buildings = refsMap[packages[i].Id]
	}
	return packages, nil
}

// CountAll returns total count of sales packages
func (r *RepositorySalesPackageImpl) CountAll(ctx context.Context, tx *sql.Tx) (int, error) {
	SQL := `SELECT COUNT(*) FROM ` + models.SalesPackageTable
	var total int
	err := tx.QueryRowContext(ctx, SQL).Scan(&total)
	return total, err
}

// FindById retrieves a sales package by ID with its building refs
func (r *RepositorySalesPackageImpl) FindById(ctx context.Context, tx *sql.Tx, id int) (models.SalesPackage, error) {
	SQL := `SELECT id, package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week, created_at, updated_at FROM ` + models.SalesPackageTable + ` WHERE id = $1`
	row := tx.QueryRowContext(ctx, SQL, id)
	var n models.NullAbleSalesPackage
	if err := row.Scan(&n.Id, &n.PackageCode, &n.Name, &n.Description, &n.Status, &n.ScreenCount, &n.Traffic, &n.Impressions, &n.PriceIdrPerWeek, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return models.SalesPackage{}, err
	}
	pkg := models.NullAbleSalesPackageToSalesPackage(n)
	buildings, err := r.findBuildingRefsBySalesPackageId(ctx, tx, pkg.Id)
	if err != nil {
		return models.SalesPackage{}, err
	}
	pkg.Buildings = buildings
	return pkg, nil
}

// Update updates name and replaces building links
func (r *RepositorySalesPackageImpl) Update(ctx context.Context, tx *sql.Tx, pkg models.SalesPackage, buildingIds []int) (models.SalesPackage, error) {
	SQL := `UPDATE ` + models.SalesPackageTable + ` SET package_code = $1, name = $2, description = $3,
		status = $4, screen_count = $5, traffic = $6, impressions = $7, price_idr_per_week = $8,
		updated_at = $9 WHERE id = $10 RETURNING updated_at`
	err := tx.QueryRowContext(ctx, SQL, pkg.PackageCode, pkg.Name, pkg.Description, pkg.Status,
		pkg.ScreenCount, pkg.Traffic, pkg.Impressions, pkg.PriceIdrPerWeek, time.Now(), pkg.Id).Scan(&pkg.UpdatedAt)
	if err != nil {
		return models.SalesPackage{}, err
	}
	if err := r.DeleteBuildingLinksBySalesPackageId(ctx, tx, pkg.Id); err != nil {
		return models.SalesPackage{}, err
	}
	if err := r.createBuildingLinks(ctx, tx, pkg.Id, buildingIds); err != nil {
		return models.SalesPackage{}, err
	}
	buildings, err := r.findBuildingRefsBySalesPackageId(ctx, tx, pkg.Id)
	if err != nil {
		return models.SalesPackage{}, err
	}
	pkg.Buildings = buildings
	return pkg, nil
}

// DeleteBuildingLinksBySalesPackageId removes all building links for a package
func (r *RepositorySalesPackageImpl) DeleteBuildingLinksBySalesPackageId(ctx context.Context, tx *sql.Tx, salesPackageId int) error {
	SQL := `DELETE FROM ` + models.SalesPackageBuildingTable + ` WHERE sales_package_id = $1`
	_, err := tx.ExecContext(ctx, SQL, salesPackageId)
	return err
}

// CreateBuildingLink inserts one sales_package_id, building_id row
func (r *RepositorySalesPackageImpl) CreateBuildingLink(ctx context.Context, tx *sql.Tx, salesPackageId int, buildingId int) error {
	SQL := `INSERT INTO ` + models.SalesPackageBuildingTable + ` (sales_package_id, building_id) VALUES ($1, $2)`
	_, err := tx.ExecContext(ctx, SQL, salesPackageId, buildingId)
	return err
}

// linkColumns is how many placeholders one link row costs. Postgres caps a statement
// at 65535 parameters; linksPerInsert keeps a batch far inside that.
const (
	linkColumns    = 2
	linksPerInsert = 1000
)

// createBuildingLinks writes the package's building links in batches.
//
// A package can now be filled from a filtered "select all", so this is no longer a
// handful of rows: a row-at-a-time insert meant one round trip per building on every
// save. Batching turns that into one statement per 1000.
//
// Duplicate ids are dropped first. The table has UNIQUE (sales_package_id,
// building_id), so a repeated id would fail the whole insert rather than be ignored
// -- and one batch failing rolls back the entire save.
func (r *RepositorySalesPackageImpl) createBuildingLinks(ctx context.Context, tx *sql.Tx, salesPackageId int, buildingIds []int) error {
	unique := dedupeBuildingIds(buildingIds)

	for start := 0; start < len(unique); start += linksPerInsert {
		end := start + linksPerInsert
		if end > len(unique) {
			end = len(unique)
		}

		SQL, args := buildBuildingLinksInsert(salesPackageId, unique[start:end])
		if _, err := tx.ExecContext(ctx, SQL, args...); err != nil {
			return err
		}
	}

	return nil
}

// buildBuildingLinksInsert renders one multi-row INSERT and its arguments. Split out
// from the exec so the placeholder numbering can be tested without a database.
func buildBuildingLinksInsert(salesPackageId int, buildingIds []int) (string, []interface{}) {
	values := make([]string, len(buildingIds))
	args := make([]interface{}, 0, len(buildingIds)*linkColumns)

	for i, buildingId := range buildingIds {
		base := i * linkColumns
		values[i] = "($" + strconv.Itoa(base+1) + ",$" + strconv.Itoa(base+2) + ")"
		args = append(args, salesPackageId, buildingId)
	}

	SQL := `INSERT INTO ` + models.SalesPackageBuildingTable +
		` (sales_package_id, building_id) VALUES ` + strings.Join(values, ",")

	return SQL, args
}

// dedupeBuildingIds keeps the first occurrence of each id and drops the rest.
func dedupeBuildingIds(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	unique := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	return unique
}

// Delete deletes a sales package (CASCADE removes junction rows)
func (r *RepositorySalesPackageImpl) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	SQL := `DELETE FROM ` + models.SalesPackageTable + ` WHERE id = $1`
	_, err := tx.ExecContext(ctx, SQL, id)
	return err
}

// FindAllFlat returns all sales packages with their buildings, optionally filtered by name search (no pagination)
func (r *RepositorySalesPackageImpl) FindAllFlat(ctx context.Context, tx *sql.Tx, search string) ([]models.SalesPackage, error) {
	var rows *sql.Rows
	var err error

	if search != "" {
		SQL := `SELECT id, package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week, created_at, updated_at FROM ` + models.SalesPackageTable + ` WHERE name ILIKE $1 ORDER BY name`
		rows, err = tx.QueryContext(ctx, SQL, "%"+search+"%")
	} else {
		SQL := `SELECT id, package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week, created_at, updated_at FROM ` + models.SalesPackageTable + ` ORDER BY name`
		rows, err = tx.QueryContext(ctx, SQL)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var packages []models.SalesPackage
	var ids []int
	for rows.Next() {
		var n models.NullAbleSalesPackage
		if err := rows.Scan(&n.Id, &n.PackageCode, &n.Name, &n.Description, &n.Status, &n.ScreenCount, &n.Traffic, &n.Impressions, &n.PriceIdrPerWeek, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		pkg := models.NullAbleSalesPackageToSalesPackage(n)
		ids = append(ids, pkg.Id)
		packages = append(packages, pkg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return packages, nil
	}
	refsMap, err := r.findBuildingRefsBySalesPackageIds(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range packages {
		packages[i].Buildings = refsMap[packages[i].Id]
	}
	return packages, nil
}

// FindByNames returns sales packages whose name matches any in the given list, each
// with its buildings
func (r *RepositorySalesPackageImpl) FindByNames(ctx context.Context, tx *sql.Tx, names []string) ([]models.SalesPackage, error) {
	if len(names) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(names))
	args := make([]interface{}, len(names))
	for i, name := range names {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		args[i] = name
	}
	SQL := `SELECT id, package_code, name, description, status, screen_count, traffic, impressions, price_idr_per_week, created_at, updated_at FROM ` + models.SalesPackageTable + ` WHERE name IN (` + strings.Join(placeholders, ",") + `)`
	rows, err := tx.QueryContext(ctx, SQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var packages []models.SalesPackage
	for rows.Next() {
		var n models.NullAbleSalesPackage
		if err := rows.Scan(&n.Id, &n.PackageCode, &n.Name, &n.Description, &n.Status, &n.ScreenCount, &n.Traffic, &n.Impressions, &n.PriceIdrPerWeek, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		packages = append(packages, models.NullAbleSalesPackageToSalesPackage(n))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Closed before the next query: one transaction runs one statement at a time.
	rows.Close()

	// The import compares a package's current buildings with the file's, to skip
	// (and not log) a package whose list did not change, so the refs come too.
	ids := make([]int, len(packages))
	for i, p := range packages {
		ids[i] = p.Id
	}
	refs, err := r.findBuildingRefsBySalesPackageIds(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range packages {
		if list, ok := refs[packages[i].Id]; ok {
			packages[i].Buildings = list
		}
	}
	return packages, nil
}

// findBuildingRefsBySalesPackageId returns enriched building ref rows for a package
func (r *RepositorySalesPackageImpl) findBuildingRefsBySalesPackageId(ctx context.Context, tx *sql.Tx, salesPackageId int) ([]models.BuildingRef, error) {
	SQL := `SELECT b.id, b.name, b.project_name, b.subdistrict, b.citytown, b.province, b.building_type, b.iris_code FROM ` + models.BuildingTable + ` b
		INNER JOIN ` + models.SalesPackageBuildingTable + ` spb ON spb.building_id = b.id
		WHERE spb.sales_package_id = $1 ORDER BY b.name`
	rows, err := tx.QueryContext(ctx, SQL, salesPackageId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []models.BuildingRef
	for rows.Next() {
		ref, err := scanBuildingRef(rows)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

// findBuildingRefsBySalesPackageIds returns map[salesPackageId][]BuildingRef
func (r *RepositorySalesPackageImpl) findBuildingRefsBySalesPackageIds(ctx context.Context, tx *sql.Tx, salesPackageIds []int) (map[int][]models.BuildingRef, error) {
	if len(salesPackageIds) == 0 {
		return make(map[int][]models.BuildingRef), nil
	}
	placeholders := make([]string, len(salesPackageIds))
	args := make([]interface{}, len(salesPackageIds))
	for i, id := range salesPackageIds {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		args[i] = id
	}
	SQL := `SELECT spb.sales_package_id, b.id, b.name, b.project_name, b.subdistrict, b.citytown, b.province, b.building_type, b.iris_code FROM ` + models.BuildingTable + ` b
		INNER JOIN ` + models.SalesPackageBuildingTable + ` spb ON spb.building_id = b.id
		WHERE spb.sales_package_id IN (` + strings.Join(placeholders, ",") + `) ORDER BY spb.sales_package_id, b.name`
	rows, err := tx.QueryContext(ctx, SQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int][]models.BuildingRef)
	for rows.Next() {
		var pkgId int
		var projectName, subdistrict, citytown, province, buildingType, irisCode sql.NullString
		var ref models.BuildingRef
		if err := rows.Scan(&pkgId, &ref.Id, &ref.Name, &projectName, &subdistrict, &citytown, &province, &buildingType, &irisCode); err != nil {
			return nil, err
		}
		ref.IrisCode = irisCode.String
		ref.ProjectName = projectName.String
		ref.Subdistrict = subdistrict.String
		ref.Citytown = citytown.String
		ref.Province = province.String
		ref.BuildingType = buildingType.String
		out[pkgId] = append(out[pkgId], ref)
	}
	return out, rows.Err()
}

// scanBuildingRef scans the 8-column enriched BuildingRef projection (the IRIS
// code is the eighth).
// Nullable columns on the buildings table are stored as sql.NullString
// to tolerate legacy NULLs, then collapsed to empty string for the API.
func scanBuildingRef(rows *sql.Rows) (models.BuildingRef, error) {
	var ref models.BuildingRef
	var projectName, subdistrict, citytown, province, buildingType, irisCode sql.NullString
	if err := rows.Scan(&ref.Id, &ref.Name, &projectName, &subdistrict, &citytown, &province, &buildingType, &irisCode); err != nil {
		return models.BuildingRef{}, err
	}
	ref.IrisCode = irisCode.String
	ref.ProjectName = projectName.String
	ref.Subdistrict = subdistrict.String
	ref.Citytown = citytown.String
	ref.Province = province.String
	ref.BuildingType = buildingType.String
	return ref, nil
}
