package quotation

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

type RepositoryQuotationImpl struct{}

func NewRepositoryQuotationImpl() RepositoryQuotationInterface {
	return &RepositoryQuotationImpl{}
}

// Every read resolves the people and the customer, because no quotation screen is
// useful without them.
// validUntilColumn reads the validity date as YYYY-MM-DD.
//
// valid_until is a DATE, but the driver scans a DATE into a string as a full RFC 3339
// timestamp ("2026-11-16T00:00:00Z"). That leaked a midnight UTC time onto a value
// that has none, and did not match the YYYY-MM-DD the API accepts on the way in.
const validUntilColumn = "to_char(q.valid_until, 'YYYY-MM-DD')"

var quotationSelect = `SELECT q.id, q.quote_number,
	q.sales_user_id, su.username, su.name, su.role,
	q.created_by_user_id, cu.name,
	q.customer_id, c.code, c.name, c.tax_id,
	q.brand_id, b.code, b.name,
	q.rate_card_version_id, rc.version_code,
	q.attention_to, q.job_title, q.contact_phone, q.contact_email,
	q.campaign_year, ` + validUntilColumn + `,
	q.discount, q.tax_rate, q.payment_terms, q.terms_conditions, q.status, q.required_approver_user_id, au.name, COALESCE(au.job_title, ''), q.version,
	q.placement_gross, q.placement_discount_amount, q.placement_net,
	q.bonus_gross, q.bonus_net, q.total_gross, q.total_net,
	q.effective_discount_amount, q.effective_discount_rate,
	q.tax, q.total_including_tax,
	q.created_at, q.updated_at, q.approved_at,
	q.approved_by_user_id, q.approved_by_name, q.approved_by_job_title, q.approved_signature_id,
	q.approval_track
	FROM ` + models.QuotationTable + ` q
	JOIN ` + models.UserTable + ` su ON su.id = q.sales_user_id
	JOIN ` + models.UserTable + ` cu ON cu.id = q.created_by_user_id
	JOIN ` + models.CustomerTable + ` c ON c.id = q.customer_id
	JOIN ` + models.BrandTable + ` b ON b.id = q.brand_id
	LEFT JOIN ` + models.RateCardVersionTable + ` rc ON rc.id = q.rate_card_version_id
	LEFT JOIN ` + models.UserTable + ` au ON au.id = q.required_approver_user_id`

// quote_number sorts by id. As text, 001/XI/2026/QT sorts after 001/I/2027/QT and
// 1000/… before 999/…; numbers are issued in creation order, so id is their order.
var quotationAllowedOrderBy = map[string]string{
	"id": "q.id", "quote_number": "q.id", "status": "q.status",
	"created_at": "q.created_at", "updated_at": "q.updated_at",
	"total_net": "q.total_net", "customer_name": "c.name",
}

func safeOrder(orderBy, orderDirection string) (string, string) {
	column, ok := quotationAllowedOrderBy[orderBy]
	if !ok {
		column = "q.created_at"
	}
	if orderDirection != "ASC" && orderDirection != "DESC" {
		orderDirection = "DESC"
	}

	return column, orderDirection
}

func scanQuotation(rows *sql.Rows) (models.Quotation, error) {
	var n models.NullAbleQuotation
	err := rows.Scan(&n.Id, &n.QuoteNumber,
		&n.SalesUserId, &n.SalesUsername, &n.SalesName, &n.SalesRole,
		&n.CreatedByUserId, &n.CreatedByName,
		&n.CustomerId, &n.CustomerCode, &n.CustomerName, &n.CustomerTaxId,
		&n.BrandId, &n.BrandCode, &n.BrandName,
		&n.RateCardVersionId, &n.RateCardVersionCode,
		&n.AttentionTo, &n.JobTitle, &n.ContactPhone, &n.ContactEmail,
		&n.CampaignYear, &n.ValidUntil,
		&n.Discount, &n.TaxRate, &n.PaymentTerms, &n.TermsConditions, &n.Status, &n.RequiredApproverUserId, &n.RequiredApproverName, &n.RequiredApproverJobTitle, &n.Version,
		&n.PlacementGross, &n.PlacementDiscountAmount, &n.PlacementNet,
		&n.BonusGross, &n.BonusNet, &n.TotalGross, &n.TotalNet,
		&n.EffectiveDiscountAmount, &n.EffectiveDiscountRate,
		&n.Tax, &n.TotalIncludingTax,
		&n.CreatedAt, &n.UpdatedAt, &n.ApprovedAt,
		&n.ApprovedByUserId, &n.ApprovedByName, &n.ApprovedByJobTitle, &n.ApprovedSignatureId,
		&n.ApprovalTrack)
	if err != nil {
		return models.Quotation{}, err
	}

	return models.NullAbleQuotationToQuotation(n), nil
}

const pendingStatusClause = "q.status IN ('pending_manager','pending_business_control','pending_ceo')"

// buildScope turns a ListScope into a WHERE clause and its arguments.
//
// The scope is what keeps a salesperson from reading someone else's pipeline, so it
// is built here rather than left to each caller to remember.
func buildScope(scope ListScope, startAt int) (string, []interface{}) {
	var clauses []string
	var args []interface{}

	// bind appends the argument AND returns its placeholder, so the two can never
	// disagree. They previously did: the placeholder was numbered after the append,
	// which made the first argument $2 and left $1 unreferenced. Postgres cannot
	// infer a type for a parameter that appears nowhere, so every scoped query --
	// meaning every list a non-admin ever loads -- failed with 42P18.
	bind := func(value interface{}) string {
		args = append(args, value)

		return "$" + strconv.Itoa(startAt+len(args)-1)
	}

	if scope.MineUserId > 0 {
		p := bind(scope.MineUserId)
		clauses = append(clauses, "(q.sales_user_id = "+p+" OR q.created_by_user_id = "+p+")")
	}
	if scope.AwaitingApprovalByUserId > 0 {
		clauses = append(clauses, "q.required_approver_user_id = "+bind(scope.AwaitingApprovalByUserId))
		clauses = append(clauses, pendingStatusClause)
	}
	switch scope.Status {
	case "":
	case StatusFilterPending:
		clauses = append(clauses, pendingStatusClause)
	default:
		clauses = append(clauses, "q.status = "+bind(scope.Status))
	}
	if scope.Search != "" {
		p := bind("%" + scope.Search + "%")
		clauses = append(clauses, "(q.quote_number ILIKE "+p+" OR c.name ILIKE "+p+" OR b.name ILIKE "+p+")")
	}

	if len(clauses) == 0 {
		return "", args
	}

	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (r *RepositoryQuotationImpl) Create(ctx context.Context, tx *sql.Tx, q models.Quotation) (models.Quotation, error) {
	SQL := `INSERT INTO ` + models.QuotationTable + ` (quote_number, sales_user_id, created_by_user_id,
		customer_id, brand_id, rate_card_version_id, attention_to, job_title, contact_phone, contact_email,
		campaign_year, valid_until, discount, tax_rate, payment_terms, terms_conditions, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING id, created_at, updated_at`
	err := tx.QueryRowContext(ctx, SQL,
		q.QuoteNumber, q.SalesUserId, q.CreatedByUserId, q.CustomerId, q.BrandId,
		nullIfZero(q.RateCardVersionId), q.AttentionTo, q.JobTitle, q.ContactPhone, q.ContactEmail,
		nullIfZero(q.CampaignYear), nullIfEmpty(q.ValidUntil), q.Discount, q.TaxRate, q.PaymentTerms, q.TermsConditions, q.Status,
	).Scan(&q.Id, &q.CreatedAt, &q.UpdatedAt)

	return q, err
}

func (r *RepositoryQuotationImpl) FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, scope ListScope) ([]models.Quotation, error) {
	column, direction := safeOrder(orderBy, orderDirection)
	where, args := buildScope(scope, 1)

	SQL := quotationSelect + where + " ORDER BY " + column + " " + direction +
		" LIMIT $" + strconv.Itoa(len(args)+1) + " OFFSET $" + strconv.Itoa(len(args)+2)
	args = append(args, take, skip)

	rows, err := tx.QueryContext(ctx, SQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Quotation
	for rows.Next() {
		item, err := scanQuotation(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func (r *RepositoryQuotationImpl) CountAll(ctx context.Context, tx *sql.Tx, scope ListScope) (int, error) {
	where, args := buildScope(scope, 1)
	SQL := `SELECT COUNT(*) FROM ` + models.QuotationTable + ` q
		JOIN ` + models.CustomerTable + ` c ON c.id = q.customer_id
		JOIN ` + models.BrandTable + ` b ON b.id = q.brand_id` + where

	var total int
	err := tx.QueryRowContext(ctx, SQL, args...).Scan(&total)

	return total, err
}

func (r *RepositoryQuotationImpl) FindById(ctx context.Context, tx *sql.Tx, id int) (models.Quotation, error) {
	rows, err := tx.QueryContext(ctx, quotationSelect+" WHERE q.id = $1", id)
	if err != nil {
		return models.Quotation{}, err
	}
	defer rows.Close()

	if !rows.Next() {
		return models.Quotation{}, sql.ErrNoRows
	}

	quotation, err := scanQuotation(rows)
	if err != nil {
		return models.Quotation{}, err
	}
	rows.Close()

	selections, err := r.FindSelections(ctx, tx, id)
	if err != nil {
		return models.Quotation{}, err
	}
	quotation.Selections = selections

	return quotation, nil
}

// UpdateDraft writes only the fields a draft owner may change. Pricing and status
// are deliberately absent: those are the server's to set on submit.
func (r *RepositoryQuotationImpl) UpdateDraft(ctx context.Context, tx *sql.Tx, q models.Quotation) error {
	SQL := `UPDATE ` + models.QuotationTable + ` SET customer_id = $1, brand_id = $2,
		attention_to = $3, job_title = $4, contact_phone = $5, contact_email = $6,
		campaign_year = $7, valid_until = $8, discount = $9, tax_rate = $10, payment_terms = $11,
		terms_conditions = $12, updated_at = $13
		WHERE id = $14`
	_, err := tx.ExecContext(ctx, SQL, q.CustomerId, q.BrandId, q.AttentionTo, q.JobTitle,
		q.ContactPhone, q.ContactEmail, nullIfZero(q.CampaignYear), nullIfEmpty(q.ValidUntil),
		q.Discount, q.TaxRate, q.PaymentTerms, q.TermsConditions, time.Now(), q.Id)

	return err
}

func (r *RepositoryQuotationImpl) UpdatePricingAndStatus(ctx context.Context, tx *sql.Tx, q models.Quotation) error {
	SQL := `UPDATE ` + models.QuotationTable + ` SET
		rate_card_version_id = $1, status = $2, required_approver_user_id = $3, version = $4,
		placement_gross = $5, placement_discount_amount = $6, placement_net = $7,
		bonus_gross = $8, bonus_net = $9, total_gross = $10, total_net = $11,
		effective_discount_amount = $12, effective_discount_rate = $13,
		tax = $14, total_including_tax = $15, approved_at = $16, updated_at = $17,
		approval_track = $18, discount = $19
		WHERE id = $20`
	_, err := tx.ExecContext(ctx, SQL,
		nullIfZero(q.RateCardVersionId), q.Status, nullIfZero(q.RequiredApproverUserId), q.Version,
		q.PlacementGross, q.PlacementDiscountAmount, q.PlacementNet,
		q.BonusGross, q.BonusNet, q.TotalGross, q.TotalNet,
		q.EffectiveDiscountAmount, q.EffectiveDiscountRate,
		q.Tax, q.TotalIncludingTax, nullIfEmpty(q.ApprovedAt), time.Now(),
		nullIfEmpty(q.ApprovalTrack), q.Discount, q.Id)

	return err
}

func (r *RepositoryQuotationImpl) Delete(ctx context.Context, tx *sql.Tx, id int) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM "+models.QuotationTable+" WHERE id = $1", id)

	return err
}

// ReplaceSelections rewrites every line of both sides wholesale. Diffing would leave
// orphaned items behind when a line changes mode. Each line is stored at the Position
// it carries.
func (r *RepositoryQuotationImpl) ReplaceSelections(ctx context.Context, tx *sql.Tx, quotationId int, selections []models.QuotationSelection) error {
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM "+models.QuotationSelectionTable+" WHERE quotation_id = $1", quotationId); err != nil {
		return err
	}

	for _, selection := range selections {
		var selectionId int
		SQL := `INSERT INTO ` + models.QuotationSelectionTable + ` (quotation_id, kind, position, mode,
			sales_package_id, sales_package_name, tvc_duration_seconds, weeks, spots, spots_base,
			gross_price, traffic, impressions, screen_count, discount, discount_amount, net_price)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`
		err := tx.QueryRowContext(ctx, SQL, quotationId, selection.Kind, selection.Position, selection.Mode,
			nullIfZero(selection.SalesPackageId), nullIfEmpty(selection.SalesPackageName),
			selection.TvcDurationSeconds, selection.Weeks, selection.Spots, selection.SpotsBase,
			selection.GrossPrice, selection.Traffic, selection.Impressions, selection.ScreenCount,
			selection.Discount, selection.DiscountAmount, selection.NetPrice,
		).Scan(&selectionId)
		if err != nil {
			return err
		}

		if err := insertSelectionItems(ctx, tx, selectionId, selection.Items); err != nil {
			return err
		}
	}

	return nil
}

func (r *RepositoryQuotationImpl) FindSelections(ctx context.Context, tx *sql.Tx, quotationId int) ([]models.QuotationSelection, error) {
	SQL := `SELECT id, quotation_id, kind, position, mode, COALESCE(sales_package_id,0), COALESCE(sales_package_name,''),
		tvc_duration_seconds, weeks, spots, spots_base, gross_price, traffic, impressions, screen_count,
		discount, discount_amount, net_price
		FROM ` + models.QuotationSelectionTable + ` WHERE quotation_id = $1 ORDER BY kind DESC, position, id`

	rows, err := tx.QueryContext(ctx, SQL, quotationId)
	if err != nil {
		return nil, err
	}

	var selections []models.QuotationSelection
	for rows.Next() {
		var s models.QuotationSelection
		if err := rows.Scan(&s.Id, &s.QuotationId, &s.Kind, &s.Position, &s.Mode, &s.SalesPackageId,
			&s.SalesPackageName, &s.TvcDurationSeconds, &s.Weeks, &s.Spots, &s.SpotsBase,
			&s.GrossPrice, &s.Traffic, &s.Impressions, &s.ScreenCount,
			&s.Discount, &s.DiscountAmount, &s.NetPrice); err != nil {
			rows.Close()
			return nil, err
		}
		s.Items = []models.QuotationSelectionItem{}
		selections = append(selections, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range selections {
		items, err := r.findSelectionItems(ctx, tx, selections[i].Id)
		if err != nil {
			return nil, err
		}
		selections[i].Items = items
	}

	return selections, nil
}

// FindCampaignLines is one query for a whole page of the list. Loading each row's
// selections instead would be a query per row plus one per selection, and would read
// every building of a quotation only to count them.
func (r *RepositoryQuotationImpl) FindCampaignLines(ctx context.Context, tx *sql.Tx, quotationIds []int) ([]models.QuotationCampaignLine, error) {
	if len(quotationIds) == 0 {
		return []models.QuotationCampaignLine{}, nil
	}

	ids := make([]string, len(quotationIds))
	for i, id := range quotationIds {
		ids[i] = strconv.Itoa(id)
	}

	SQL := `SELECT s.quotation_id, s.kind, s.mode, COALESCE(s.sales_package_name, ''), s.weeks,
		(SELECT COUNT(*) FROM ` + models.QuotationSelectionItemTable + ` i WHERE i.quotation_selection_id = s.id)
		FROM ` + models.QuotationSelectionTable + ` s
		WHERE s.quotation_id = ANY(string_to_array($1, ',')::bigint[])
		ORDER BY s.quotation_id, s.kind DESC, s.position, s.id`

	rows, err := tx.QueryContext(ctx, SQL, strings.Join(ids, ","))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := []models.QuotationCampaignLine{}
	for rows.Next() {
		var l models.QuotationCampaignLine
		if err := rows.Scan(&l.QuotationId, &l.Kind, &l.Mode, &l.SalesPackageName, &l.Weeks, &l.BuildingCount); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}

	return lines, rows.Err()
}

func (r *RepositoryQuotationImpl) findSelectionItems(ctx context.Context, tx *sql.Tx, selectionId int) ([]models.QuotationSelectionItem, error) {
	SQL := `SELECT id, quotation_selection_id, COALESCE(building_id,0), building_name,
		COALESCE(building_iris_code,''), COALESCE(building_type,''), COALESCE(citytown,''),
		unit_price_idr, traffic, impressions
		FROM ` + models.QuotationSelectionItemTable + ` WHERE quotation_selection_id = $1
		ORDER BY building_name`

	rows, err := tx.QueryContext(ctx, SQL, selectionId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.QuotationSelectionItem{}
	for rows.Next() {
		var item models.QuotationSelectionItem
		if err := rows.Scan(&item.Id, &item.QuotationSelectionId, &item.BuildingId,
			&item.BuildingName, &item.BuildingIrisCode, &item.BuildingType, &item.Citytown,
			&item.UnitPriceIdr, &item.Traffic, &item.Impressions); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *RepositoryQuotationImpl) CreateVersionSnapshot(ctx context.Context, tx *sql.Tx, quotationId int, version int, snapshot []byte, approverUserId int) error {
	SQL := `INSERT INTO ` + models.QuotationVersionTable + ` (quotation_id, version, snapshot, required_approver_user_id)
		VALUES ($1,$2,$3,$4)`
	_, err := tx.ExecContext(ctx, SQL, quotationId, version, snapshot, nullIfZero(approverUserId))

	return err
}

func (r *RepositoryQuotationImpl) CreateApproval(ctx context.Context, tx *sql.Tx, a models.QuotationApproval) error {
	SQL := `INSERT INTO ` + models.QuotationApprovalTable + ` (quotation_id, version, actor_user_id,
		actor_role, action, comment) VALUES ($1,$2,$3,$4,$5,$6)`
	_, err := tx.ExecContext(ctx, SQL, a.QuotationId, a.Version, nullIfZero(a.ActorUserId),
		a.ActorRole, a.Action, nullIfEmpty(a.Comment))

	return err
}

func (r *RepositoryQuotationImpl) FindApprovals(ctx context.Context, tx *sql.Tx, quotationId int) ([]models.QuotationApproval, error) {
	SQL := `SELECT a.id, a.quotation_id, a.version, COALESCE(a.actor_user_id,0), COALESCE(u.name,''),
		COALESCE(a.actor_role,''), a.action, COALESCE(a.comment,''), a.created_at
		FROM ` + models.QuotationApprovalTable + ` a
		LEFT JOIN ` + models.UserTable + ` u ON u.id = a.actor_user_id
		WHERE a.quotation_id = $1 ORDER BY a.created_at ASC, a.id ASC`

	rows, err := tx.QueryContext(ctx, SQL, quotationId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []models.QuotationApproval{}
	for rows.Next() {
		var a models.QuotationApproval
		if err := rows.Scan(&a.Id, &a.QuotationId, &a.Version, &a.ActorUserId, &a.ActorName,
			&a.ActorRole, &a.Action, &a.Comment, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}

	return list, rows.Err()
}

// quoteNumberLockKey namespaces the advisory lock NextQuoteNumber takes, so it cannot
// clash with any other pg_advisory lock in the database. The year is the second key.
const quoteNumberLockKey = 51540 // "QT"

var romanMonths = [...]string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}

// FormatQuoteNumber renders <seq>/<roman month>/<year>/QT, e.g. 001/XI/2026/QT.
// The sequence is padded to three digits and simply grows past 999.
func FormatQuoteNumber(seq int, month time.Month, year int) string {
	return fmt.Sprintf("%03d/%s/%d/QT", seq, romanMonths[month-1], year)
}

// quoteNumberPattern matches every number issued in a year, whatever its month.
// Numbers in the retired Q-<year>-<seq> format never match, so the new sequence
// starts at 001 and old numbers keep their own.
func quoteNumberPattern(year int) string {
	return fmt.Sprintf(`^[0-9]+/[IVX]+/%d/QT$`, year)
}

// NextQuoteNumber produces <seq>/<roman month>/<year>/QT. The sequence runs through
// the year and only the month part follows the calendar: 015/XI/2026/QT is followed
// by 016/XII/2026/QT, then 001/I/2027/QT.
//
// It takes the highest sequence issued, not a count of rows, so deleting a draft
// never hands out a number that is still in use. A transaction-scoped advisory lock
// per year makes two concurrent creates wait for each other instead of picking the
// same number; the unique constraint on quote_number remains as the backstop.
func (r *RepositoryQuotationImpl) NextQuoteNumber(ctx context.Context, tx *sql.Tx, at time.Time) (string, error) {
	year := at.Year()

	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1, $2)", quoteNumberLockKey, year); err != nil {
		return "", err
	}

	var highest int
	err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(split_part(quote_number, '/', 1)::int), 0) FROM "+models.QuotationTable+
			" WHERE quote_number ~ $1", quoteNumberPattern(year)).Scan(&highest)
	if err != nil {
		return "", err
	}

	return FormatQuoteNumber(highest+1, at.Month(), year), nil
}

// CountByUser backs the guard that stops a user being deleted while quotations still
// name them. quotations.sales_user_id and created_by_user_id are both ON DELETE
// RESTRICT, so without this the operator would see a 500 instead of a readable message.
func (r *RepositoryQuotationImpl) CountByUser(ctx context.Context, tx *sql.Tx, userId int) (int, error) {
	var total int
	err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM "+models.QuotationTable+" WHERE sales_user_id = $1 OR created_by_user_id = $1",
		userId).Scan(&total)

	return total, err
}

func (r *RepositoryQuotationImpl) CountByStatus(ctx context.Context, tx *sql.Tx, scope ListScope) (map[string]int, error) {
	// The same joins as CountAll, so any scope the list accepts (search included)
	// counts here too.
	where, args := buildScope(scope, 1)
	rows, err := tx.QueryContext(ctx, `SELECT q.status, COUNT(*) FROM `+models.QuotationTable+` q
		JOIN `+models.CustomerTable+` c ON c.id = q.customer_id
		JOIN `+models.BrandTable+` b ON b.id = q.brand_id`+where+` GROUP BY q.status`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var status string
		var total int
		if err := rows.Scan(&status, &total); err != nil {
			return nil, err
		}
		counts[status] = total
	}

	return counts, rows.Err()
}

// itemColumns is how many placeholders one item row costs. Postgres caps a
// statement at 65535 parameters; itemsPerInsert keeps a batch well inside that with
// room to spare, and small enough that one failed statement is cheap to roll back.
const (
	itemColumns    = 9
	itemsPerInsert = 500
)

// insertSelectionItems writes the building snapshots in batches rather than one
// statement per building.
//
// A selection can now hold every priced building at once, and a row-at-a-time insert
// made submitting such a quotation one round trip per building. Batching turns that
// into one statement per 500.
func insertSelectionItems(ctx context.Context, tx *sql.Tx, selectionId int, items []models.QuotationSelectionItem) error {
	for start := 0; start < len(items); start += itemsPerInsert {
		end := start + itemsPerInsert
		if end > len(items) {
			end = len(items)
		}

		SQL, args := buildSelectionItemsInsert(selectionId, items[start:end])
		if _, err := tx.ExecContext(ctx, SQL, args...); err != nil {
			return err
		}
	}

	return nil
}

// buildSelectionItemsInsert renders one multi-row INSERT and its arguments.
//
// Split out from the exec so the placeholder numbering can be tested without a
// database. That numbering is worth guarding: getting it wrong is what broke every
// scoped quotation list with a 42P18, and a batch insert has the same hazard nine
// columns at a time.
func buildSelectionItemsInsert(selectionId int, items []models.QuotationSelectionItem) (string, []interface{}) {
	values := make([]string, len(items))
	args := make([]interface{}, 0, len(items)*itemColumns)

	for i, item := range items {
		base := i * itemColumns
		placeholders := make([]string, itemColumns)
		for column := range placeholders {
			placeholders[column] = "$" + strconv.Itoa(base+column+1)
		}
		values[i] = "(" + strings.Join(placeholders, ",") + ")"

		args = append(args, selectionId, nullIfZero(item.BuildingId), item.BuildingName,
			item.BuildingIrisCode, item.BuildingType, item.Citytown,
			item.UnitPriceIdr, item.Traffic, item.Impressions)
	}

	SQL := `INSERT INTO ` + models.QuotationSelectionItemTable + ` (quotation_selection_id,
		building_id, building_name, building_iris_code, building_type, citytown,
		unit_price_idr, traffic, impressions) VALUES ` + strings.Join(values, ",")

	return SQL, args
}

func nullIfZero(value int) interface{} {
	if value == 0 {
		return nil
	}

	return value
}

func nullIfEmpty(value string) interface{} {
	if value == "" {
		return nil
	}

	return value
}

// SetApprovalSignature records who signed the approval, as they were at that moment.
func (r *RepositoryQuotationImpl) SetApprovalSignature(ctx context.Context, tx *sql.Tx, quotationId int, signature models.QuotationApprovalSignature) error {
	SQL := `UPDATE ` + models.QuotationTable + ` SET approved_by_user_id = $1, approved_by_name = $2,
		approved_by_job_title = $3, approved_signature_id = $4 WHERE id = $5`
	_, err := tx.ExecContext(ctx, SQL, nullIfZero(signature.UserId), signature.Name,
		nullIfEmpty(signature.JobTitle), nullIfZero(signature.SignatureId), quotationId)

	return err
}
