package quotation

import (
	"context"
	"database/sql"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
)

// ListScope decides which quotations a caller sees.
type ListScope struct {
	// MineUserId limits results to this user's own pipeline: the quotations they
	// commercially own (sales_user_id) and the ones they entered for someone else
	// (created_by_user_id). Before 2026-11-26 it matched the owner only, so a proxy
	// lost sight of every quotation they had entered for another seller.
	MineUserId int
	// AwaitingApprovalByUserId limits results to this user's approval queue.
	AwaitingApprovalByUserId int
	// Status filters by a single status when set, or by every pending status when it
	// is StatusFilterPending.
	Status string
	Search string
}

// StatusFilterPending selects all three pending statuses at once.
//
// The list's Pending tab means "with an approver", whichever approver that is. With
// only exact statuses accepted, the tab sent no filter and showed every quotation.
const StatusFilterPending = "pending"

type RepositoryQuotationInterface interface {
	Create(ctx context.Context, tx *sql.Tx, quotation models.Quotation) (models.Quotation, error)
	FindAll(ctx context.Context, tx *sql.Tx, take int, skip int, orderBy string, orderDirection string, scope ListScope) ([]models.Quotation, error)
	CountAll(ctx context.Context, tx *sql.Tx, scope ListScope) (int, error)
	FindById(ctx context.Context, tx *sql.Tx, id int) (models.Quotation, error)
	UpdateDraft(ctx context.Context, tx *sql.Tx, quotation models.Quotation) error
	UpdatePricingAndStatus(ctx context.Context, tx *sql.Tx, quotation models.Quotation) error
	Delete(ctx context.Context, tx *sql.Tx, id int) error

	ReplaceSelections(ctx context.Context, tx *sql.Tx, quotationId int, selections []models.QuotationSelection) error
	FindSelections(ctx context.Context, tx *sql.Tx, quotationId int) ([]models.QuotationSelection, error)

	// FindCampaignLines summarises the selections of many quotations in one query,
	// for the list, without loading their buildings.
	FindCampaignLines(ctx context.Context, tx *sql.Tx, quotationIds []int) ([]models.QuotationCampaignLine, error)

	CreateVersionSnapshot(ctx context.Context, tx *sql.Tx, quotationId int, version int, snapshot []byte, approverUserId int) error
	CreateApproval(ctx context.Context, tx *sql.Tx, approval models.QuotationApproval) error
	// SetApprovalSignature copies the approver's name, job title and signature onto
	// the quotation when it is approved (2026-11-12).
	SetApprovalSignature(ctx context.Context, tx *sql.Tx, quotationId int, signature models.QuotationApprovalSignature) error
	FindApprovals(ctx context.Context, tx *sql.Tx, quotationId int) ([]models.QuotationApproval, error)

	// NextQuoteNumber reserves the next number for a quotation created at `at`, in the
	// form <seq>/<roman month>/<year>/QT. The sequence runs through the year.
	NextQuoteNumber(ctx context.Context, tx *sql.Tx, at time.Time) (string, error)

	// CountByStatus backs the list's status tab counts. It applies the same scope as
	// the list, so a tab's count always matches the rows it shows.
	CountByStatus(ctx context.Context, tx *sql.Tx, scope ListScope) (map[string]int, error)

	// CountByUser counts the quotations a user owns or entered, which is what stops
	// that user being deleted.
	CountByUser(ctx context.Context, tx *sql.Tx, userId int) (int, error)

	// FindTermsMaster reads the master Terms & Conditions (2026-12-23), or
	// sql.ErrNoRows when none is stored.
	FindTermsMaster(ctx context.Context, tx *sql.Tx) (models.QuotationTermsMaster, error)
	// SaveTermsMaster stores the master Terms & Conditions, noting who saved them.
	SaveTermsMaster(ctx context.Context, tx *sql.Tx, text string, userId int) error
}
