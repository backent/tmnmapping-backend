package quotation

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
)

func (r *RepositoryQuotationImpl) FindTermsMaster(ctx context.Context, tx *sql.Tx) (models.QuotationTermsMaster, error) {
	var master models.QuotationTermsMaster
	err := tx.QueryRowContext(ctx, `SELECT s.value, s.updated_at, COALESCE(u.name, '')
		FROM `+models.QuotationSettingsTable+` s
		LEFT JOIN `+models.UserTable+` u ON u.id = s.updated_by_user_id
		WHERE s.key = $1`, models.QuotationSettingTermsConditions).
		Scan(&master.TermsConditions, &master.UpdatedAt, &master.UpdatedByName)

	return master, err
}

func (r *RepositoryQuotationImpl) SaveTermsMaster(ctx context.Context, tx *sql.Tx, text string, userId int) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO `+models.QuotationSettingsTable+`
		(key, value, updated_at, updated_by_user_id) VALUES ($1, $2, CURRENT_TIMESTAMP, $3)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
			updated_at = EXCLUDED.updated_at, updated_by_user_id = EXCLUDED.updated_by_user_id`,
		models.QuotationSettingTermsConditions, text, nullIfZero(userId))

	return err
}
