package salespackage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesBuilding "github.com/malikabdulaziz/tmn-backend/repositories/building"
	repositoriesChangeHistory "github.com/malikabdulaziz/tmn-backend/repositories/changehistory"
	repositoriesSalesPackage "github.com/malikabdulaziz/tmn-backend/repositories/salespackage"
	webSalesPackage "github.com/malikabdulaziz/tmn-backend/web/salespackage"
	"github.com/xuri/excelize/v2"
)

type ServiceSalesPackageImpl struct {
	DB                              *sql.DB
	RepositorySalesPackageInterface repositoriesSalesPackage.RepositorySalesPackageInterface
	RepositoryBuildingInterface     repositoriesBuilding.RepositoryBuildingInterface
	RepositoryChangeHistory         repositoriesChangeHistory.RepositoryChangeHistoryInterface
}

func NewServiceSalesPackageImpl(
	db *sql.DB,
	repoSalesPackage repositoriesSalesPackage.RepositorySalesPackageInterface,
	repoBuilding repositoriesBuilding.RepositoryBuildingInterface,
	repoChangeHistory repositoriesChangeHistory.RepositoryChangeHistoryInterface,
) ServiceSalesPackageInterface {
	return &ServiceSalesPackageImpl{
		DB:                              db,
		RepositorySalesPackageInterface: repoSalesPackage,
		RepositoryBuildingInterface:     repoBuilding,
		RepositoryChangeHistory:         repoChangeHistory,
	}
}

// validateBuildingIdsErr ensures all building ids exist; panics with BadRequest if any invalid
func (s *ServiceSalesPackageImpl) validateBuildingIdsErr(ctx context.Context, tx *sql.Tx, buildingIds []int) {
	for _, bid := range buildingIds {
		_, err := s.RepositoryBuildingInterface.FindById(ctx, tx, bid)
		if err == sql.ErrNoRows {
			panic(exceptions.NewBadRequest("building not found"))
		}
		helpers.PanicIfError(err)
	}
}

// Create creates a new sales package with building links
func (s *ServiceSalesPackageImpl) Create(ctx context.Context, request webSalesPackage.CreateSalesPackageRequest, actor Actor) webSalesPackage.SalesPackageResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	s.validateBuildingIdsErr(ctx, tx, request.BuildingIds)

	pkg := models.SalesPackage{
		PackageCode: request.PackageCode,
		Name:        request.Name,
		Description: request.Description,
		Status:      request.Status,
		ScreenCount: request.ScreenCount,
		Traffic:     request.Traffic,
		Impressions: request.Impressions,

		PriceIdrPerWeek: request.PriceIdrPerWeek,
	}
	created, err := s.RepositorySalesPackageInterface.Create(ctx, tx, pkg, request.BuildingIds)
	helpers.PanicIfError(err)
	s.recordPackageChanges(ctx, tx, creationChanges(created, newStamp(actor, models.ChangeSourceForm, "")))
	return s.modelToResponse(created)
}

// FindAll retrieves all sales packages with pagination
func (s *ServiceSalesPackageImpl) FindAll(ctx context.Context, request webSalesPackage.SalesPackageRequestFindAll) ([]webSalesPackage.SalesPackageResponse, int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	list, err := s.RepositorySalesPackageInterface.FindAll(ctx, tx, request.GetTake(), request.GetSkip(), request.GetOrderBy(), request.GetOrderDirection())
	helpers.PanicIfError(err)
	total, err := s.RepositorySalesPackageInterface.CountAll(ctx, tx)
	helpers.PanicIfError(err)

	responses := make([]webSalesPackage.SalesPackageResponse, len(list))
	for i, p := range list {
		responses[i] = s.modelToResponse(p)
	}
	return responses, total
}

// FindById retrieves a sales package by ID
func (s *ServiceSalesPackageImpl) FindById(ctx context.Context, id int) webSalesPackage.SalesPackageResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	pkg, err := s.RepositorySalesPackageInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("sales package not found"))
	}
	helpers.PanicIfError(err)
	return s.modelToResponse(pkg)
}

// Update updates a sales package and replaces building links, recording every field
// that changed under one change id. A save that changes nothing writes nothing --
// neither the package nor its history.
func (s *ServiceSalesPackageImpl) Update(ctx context.Context, request webSalesPackage.UpdateSalesPackageRequest, id int, actor Actor) webSalesPackage.SalesPackageResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing, err := s.RepositorySalesPackageInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("sales package not found"))
	}
	helpers.PanicIfError(err)

	s.validateBuildingIdsErr(ctx, tx, request.BuildingIds)

	proposed := existing
	proposed.PackageCode = request.PackageCode
	proposed.Name = request.Name
	proposed.Description = request.Description
	proposed.Status = request.Status
	proposed.ScreenCount = request.ScreenCount
	proposed.Traffic = request.Traffic
	proposed.Impressions = request.Impressions
	proposed.PriceIdrPerWeek = request.PriceIdrPerWeek

	stamp := newStamp(actor, models.ChangeSourceForm, "")
	if len(diffPackages(existing, proposed, stamp)) == 0 && sameBuildings(existing.Buildings, request.BuildingIds) {
		return s.modelToResponse(existing)
	}

	updated, err := s.RepositorySalesPackageInterface.Update(ctx, tx, proposed, request.BuildingIds)
	helpers.PanicIfError(err)
	// Diffed against what was written, so the building lines name what is now linked.
	s.recordPackageChanges(ctx, tx, diffPackages(existing, updated, stamp))
	return s.modelToResponse(updated)
}

// Delete deletes a sales package. The deletion is recorded first, while the package
// row still exists for the history row to point at; deleting it then nulls that
// pointer, and the code and name keep the record readable.
func (s *ServiceSalesPackageImpl) Delete(ctx context.Context, id int, actor Actor) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing, err := s.RepositorySalesPackageInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("sales package not found"))
	}
	helpers.PanicIfError(err)
	s.recordPackageChanges(ctx, tx, []models.SalesPackageChange{
		deletionChange(existing, newStamp(actor, models.ChangeSourceForm, "")),
	})
	err = s.RepositorySalesPackageInterface.Delete(ctx, tx, id)
	helpers.PanicIfError(err)
}

// importRowError is one row of the import file that could not be matched to a
// building. Every such row is reported at once, so the file can be fixed in one go.
type importRowError struct {
	Row     int    `json:"row"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	Message string `json:"message"`
}

// importDuplicate is a building listed more than once for the same package.
type importDuplicate struct {
	Name         string `json:"name"`
	BuildingName string `json:"building_name"`
	IrisCode     string `json:"iris_code"`
	Rows         []int  `json:"rows"`
}

// buildingLookup resolves an import row to a building: by IRIS code when the row
// has one, by building name otherwise. Both are matched case-insensitively, and a
// key that matches more than one building is refused rather than guessed.
type buildingLookup struct {
	byIris map[string][]int
	byName map[string][]int
	byId   map[int]models.Building
}

func newBuildingLookup(buildings []models.Building) buildingLookup {
	l := buildingLookup{
		byIris: map[string][]int{},
		byName: map[string][]int{},
		byId:   map[int]models.Building{},
	}
	for _, b := range buildings {
		l.byId[b.Id] = b
		if iris := normalizeIrisCode(b.IrisCode); iris != "" {
			l.byIris[iris] = append(l.byIris[iris], b.Id)
		}
		if name := normalizeBuildingName(b.Name); name != "" {
			l.byName[name] = append(l.byName[name], b.Id)
		}
	}

	return l
}

func normalizeIrisCode(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

func normalizeBuildingName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// resolve returns the building id for a row, 0 when the row names no building, or
// an error message when it names one that cannot be pinned down.
func (l buildingLookup) resolve(irisCode, buildingName string) (int, string) {
	if iris := normalizeIrisCode(irisCode); iris != "" {
		switch ids := l.byIris[iris]; len(ids) {
		case 0:
			return 0, "IRIS code not found"
		case 1:
			return ids[0], ""
		default:
			return 0, fmt.Sprintf("IRIS code matches %d buildings", len(ids))
		}
	}

	if name := normalizeBuildingName(buildingName); name != "" {
		switch ids := l.byName[name]; len(ids) {
		case 0:
			return 0, "Building not found"
		case 1:
			return ids[0], ""
		default:
			return 0, fmt.Sprintf("Building name matches %d buildings; use its IRIS code instead", len(ids))
		}
	}

	return 0, ""
}

// Import parses an xlsx or csv file and sets the buildings of each package it
// names (2026-11-12).
//
// Columns: Name (the package), IRIS Code and/or Building Name. A row is matched to
// its building by IRIS code when it has one, by building name otherwise.
//
// A package that already exists under that name keeps its id, code, price and
// figures; only its building list is replaced by the file's. A new name creates a
// package with a generated code. The import is all-or-nothing: any unmatched or
// duplicate row fails the whole file, with every problem listed.
//
// A package whose building list already matches the file is neither rewritten nor
// logged. The upload is recorded as one import batch naming the file, and each
// package it changes is one save in that package's history (2026-11-26).
func (s *ServiceSalesPackageImpl) Import(ctx context.Context, fileBytes []byte, fileType string, fileName string, actor Actor) []webSalesPackage.SalesPackageResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	var rows [][]string
	switch strings.ToLower(fileType) {
	case "xlsx":
		rows, err = spParseXLSX(fileBytes)
		helpers.PanicIfError(err)
	case "csv":
		rows, err = spParseCSV(fileBytes)
		helpers.PanicIfError(err)
	default:
		panic(exceptions.NewBadRequestError("Unsupported file type. Use xlsx or csv."))
	}

	if len(rows) < 2 {
		panic(exceptions.NewBadRequestError("File must contain a header row and at least one data row."))
	}

	colMap := spMapHeaderColumns(rows[0])

	if _, exists := colMap["name"]; !exists {
		panic(exceptions.NewBadRequestError("Missing required column: name"))
	}
	_, hasIris := colMap["iris_code"]
	_, hasBuildingName := colMap["building_name"]
	if !hasIris && !hasBuildingName {
		panic(exceptions.NewBadRequestError("Missing required column: iris_code or building_name"))
	}

	allBuildings, err := s.RepositoryBuildingInterface.FindAllDropdown(ctx, tx)
	helpers.PanicIfError(err)
	lookup := newBuildingLookup(allBuildings)

	// Group rows by package name (each row has one building)
	type importGroup struct {
		name        string
		buildingIds []int
		seenAt      map[int]int // buildingId -> first Excel row number
	}
	nameOrder := []string{}
	groups := map[string]*importGroup{}

	var rowErrors []importRowError
	duplicateIndex := map[string]*importDuplicate{} // key: name + "|" + buildingId
	duplicateOrder := []string{}

	dataRows := 0
	for i, row := range rows[1:] {
		excelRow := i + 2 // header is Excel row 1; data rows start at 2

		name := spGetColValue(row, colMap, "name")
		if name == "" {
			continue
		}
		dataRows++

		if _, exists := groups[name]; !exists {
			groups[name] = &importGroup{name: name, seenAt: map[int]int{}}
			nameOrder = append(nameOrder, name)
		}

		irisCode := spGetColValue(row, colMap, "iris_code")
		buildingName := spGetColValue(row, colMap, "building_name")

		bid, problem := lookup.resolve(irisCode, buildingName)
		if problem != "" {
			value := irisCode
			if value == "" {
				value = buildingName
			}
			rowErrors = append(rowErrors, importRowError{Row: excelRow, Name: name, Value: value, Message: problem})

			continue
		}
		if bid == 0 {
			continue
		}

		group := groups[name]
		if firstRow, dup := group.seenAt[bid]; dup {
			key := fmt.Sprintf("%s|%d", name, bid)
			if entry, ok := duplicateIndex[key]; ok {
				entry.Rows = append(entry.Rows, excelRow)
			} else {
				building := lookup.byId[bid]
				duplicateIndex[key] = &importDuplicate{
					Name:         name,
					BuildingName: building.Name,
					IrisCode:     building.IrisCode,
					Rows:         []int{firstRow, excelRow},
				}
				duplicateOrder = append(duplicateOrder, key)
			}

			continue
		}
		group.seenAt[bid] = excelRow
		group.buildingIds = append(group.buildingIds, bid)
	}

	if len(rowErrors) > 0 || len(duplicateIndex) > 0 {
		duplicates := make([]importDuplicate, 0, len(duplicateOrder))
		for _, key := range duplicateOrder {
			duplicates = append(duplicates, *duplicateIndex[key])
		}
		if rowErrors == nil {
			rowErrors = []importRowError{}
		}

		message := "Duplicate rows found: the same sales package cannot reference the same building more than once."
		if len(rowErrors) > 0 {
			message = fmt.Sprintf("%d row(s) could not be matched to a building.", len(rowErrors))
		}
		panic(exceptions.NewBadRequestWithExtras(message, map[string]interface{}{
			"row_errors": rowErrors,
			"duplicates": duplicates,
		}))
	}

	// Existing packages are updated in place, so a name must point at one package.
	existing, err := s.RepositorySalesPackageInterface.FindByNames(ctx, tx, nameOrder)
	helpers.PanicIfError(err)
	existingByName := map[string][]models.SalesPackage{}
	for _, ep := range existing {
		existingByName[ep.Name] = append(existingByName[ep.Name], ep)
	}
	for _, name := range nameOrder {
		if n := len(existingByName[name]); n > 1 {
			panic(exceptions.NewBadRequestError(fmt.Sprintf(
				"%d sales packages are named %q, so the import cannot tell which to update. Rename them first.", n, name)))
		}
	}

	batch := models.ImportBatch{
		Id:          helpers.NewUUID(),
		Kind:        models.ImportBatchKindSalesPackages,
		FileName:    fileName,
		ActorUserId: actor.UserId,
		ActorRole:   actor.Role,
		RowCount:    dataRows,
	}
	history := []models.SalesPackageChange{}

	responses := make([]webSalesPackage.SalesPackageResponse, 0, len(nameOrder))
	for _, name := range nameOrder {
		group := groups[name]

		if matches := existingByName[name]; len(matches) == 1 {
			current := matches[0]
			if sameBuildings(current.Buildings, group.buildingIds) {
				batch.UnchangedCount++
				responses = append(responses, s.modelToResponse(current))

				continue
			}

			// Only the building list comes from the file; the package keeps its id,
			// code, price and figures, so quotations and rate cards still point at it.
			updated, err := s.RepositorySalesPackageInterface.Update(ctx, tx, current, group.buildingIds)
			helpers.PanicIfError(err)
			history = append(history, diffPackages(current, updated,
				newStamp(actor, models.ChangeSourceImport, batch.Id))...)
			batch.UpdatedCount++
			responses = append(responses, s.modelToResponse(updated))

			continue
		}

		// The import sheet carries only a name and its buildings. Generate a code
		// and default the rest; the unique + NOT NULL constraints must still hold.
		pkg := models.SalesPackage{
			PackageCode: spGenerateCode(group.name),
			Name:        group.name,
			Status:      models.StatusActive,
		}
		created, err := s.RepositorySalesPackageInterface.Create(ctx, tx, pkg, group.buildingIds)
		helpers.PanicIfError(err)
		history = append(history, creationChanges(created,
			newStamp(actor, models.ChangeSourceImport, batch.Id))...)
		batch.CreatedCount++
		responses = append(responses, s.modelToResponse(created))
	}

	// The batch goes before the rows that point at it.
	helpers.PanicIfError(s.RepositoryChangeHistory.CreateImportBatch(ctx, tx, batch))
	s.recordPackageChanges(ctx, tx, history)

	return responses
}

// Export generates an xlsx file with all sales packages
func (s *ServiceSalesPackageImpl) Export(ctx context.Context, search string) ([]byte, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer helpers.CommitOrRollback(tx)

	packages, err := s.RepositorySalesPackageInterface.FindAllFlat(ctx, tx, search)
	if err != nil {
		return nil, err
	}

	return buildSalesPackageExcel(packages)
}

func (s *ServiceSalesPackageImpl) modelToResponse(p models.SalesPackage) webSalesPackage.SalesPackageResponse {
	buildings := make([]webSalesPackage.BuildingRefResponse, len(p.Buildings))
	for i, b := range p.Buildings {
		buildings[i] = webSalesPackage.BuildingRefResponse{
			Id:           b.Id,
			Name:         b.Name,
			ProjectName:  b.ProjectName,
			Subdistrict:  b.Subdistrict,
			Citytown:     b.Citytown,
			Province:     b.Province,
			BuildingType: b.BuildingType,
			IrisCode:     b.IrisCode,
		}
	}
	return webSalesPackage.SalesPackageResponse{
		Id:          p.Id,
		PackageCode: p.PackageCode,
		Name:        p.Name,
		Description: p.Description,
		Status:      p.Status,
		ScreenCount: p.ScreenCount,
		Traffic:     p.Traffic,
		Impressions: p.Impressions,

		PriceIdrPerWeek: p.PriceIdrPerWeek,

		Buildings: buildings,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// --- Import helpers ---

func spParseXLSX(fileBytes []byte) ([][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(fileBytes))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheetName := f.GetSheetName(0)
	return f.GetRows(sheetName)
}

func spParseCSV(fileBytes []byte) ([][]string, error) {
	reader := csv.NewReader(bytes.NewReader(fileBytes))
	var rows [][]string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, record)
	}
	return rows, nil
}

func spMapHeaderColumns(header []string) map[string]int {
	colMap := make(map[string]int)
	for i, h := range header {
		normalized := strings.ToLower(strings.TrimSpace(h))
		normalized = strings.ReplaceAll(normalized, "-", "_")
		normalized = strings.ReplaceAll(normalized, " ", "_")
		switch normalized {
		case "name":
			colMap["name"] = i
		case "building_name", "buildingname", "building_names", "buildingnames", "buildings":
			colMap["building_name"] = i
		case "iris_code", "iriscode", "iris", "building_iris_code":
			colMap["iris_code"] = i
		}
	}
	return colMap
}

func spGetColValue(row []string, colMap map[string]int, key string) string {
	idx, exists := colMap[key]
	if !exists || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// --- Export helpers ---

func spMustCell(col, row int) string {
	s, _ := excelize.CoordinatesToCellName(col, row)
	return s
}

// buildSalesPackageExcel writes one row per package building, in the same columns
// the import reads, so an export can be edited and imported back. The IRIS code is
// what the import matches on; the building name is there for the reader.
func buildSalesPackageExcel(packages []models.SalesPackage) ([]byte, error) {
	f := excelize.NewFile()
	const sheet = "Sheet1"

	headers := []string{"Name", "IRIS Code", "Building Name"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}

	rowIdx := 2
	for _, pkg := range packages {
		if len(pkg.Buildings) == 0 {
			_ = f.SetCellValue(sheet, spMustCell(1, rowIdx), pkg.Name)
			rowIdx++

			continue
		}
		for _, b := range pkg.Buildings {
			_ = f.SetCellValue(sheet, spMustCell(1, rowIdx), pkg.Name)
			_ = f.SetCellValue(sheet, spMustCell(2, rowIdx), b.IrisCode)
			_ = f.SetCellValue(sheet, spMustCell(3, rowIdx), b.Name)
			rowIdx++
		}
	}

	_ = f.SetSheetName(sheet, "Sales Packages")

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// spGenerateCode derives a stable package code from a name, for packages created by
// the XLSX import, which carries no code column. Uppercased, non-alphanumerics
// collapsed to a dash, trimmed to fit VARCHAR(50).
//
// Collisions are possible for names that differ only in punctuation; the unique
// constraint turns that into a visible error rather than a silent merge.
func spGenerateCode(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToUpper(strings.TrimSpace(name)) {
		switch {
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteRune('-')
			lastDash = true
		}
	}

	code := strings.Trim(b.String(), "-")
	if code == "" {
		code = "PACKAGE"
	}
	if len(code) > 50 {
		code = code[:50]
	}

	return code
}

// GenerateCodeForTest exposes spGenerateCode to the package's external test file.
func GenerateCodeForTest(name string) string { return spGenerateCode(name) }
