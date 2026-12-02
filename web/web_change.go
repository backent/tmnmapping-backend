package web

import (
	"net/http"
	"strconv"
)

// ChangePagination reads take and skip for a change-history list: 20 entries by
// default, at most 100.
func ChangePagination(r *http.Request) (int, int) {
	take, skip := 20, 0
	if raw := r.URL.Query().Get("take"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			take = parsed
		}
	}
	if take > 100 {
		take = 100
	}
	if raw := r.URL.Query().Get("skip"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			skip = parsed
		}
	}

	return take, skip
}

// ChangeEntryResponse is one save in a change history (2026-11-26): who, when, how,
// and every field that save changed. Rows written by one save share a change id and
// are returned together, so a three-field form save reads as one entry, not three.
type ChangeEntryResponse struct {
	ChangeId string `json:"change_id"`
	Action   string `json:"action"`
	Source   string `json:"source"`

	// Set for an import only: the upload this change came from and its file name.
	BatchId  string `json:"batch_id"`
	FileName string `json:"file_name"`

	ActorUserId int    `json:"actor_user_id"`
	ActorName   string `json:"actor_name"`
	ActorRole   string `json:"actor_role"`

	CreatedAt string `json:"created_at"`

	Fields []ChangeFieldResponse `json:"fields"`
}

// ChangeFieldResponse is one field of a save, old value to new. Empty means "had no
// value": no old value on creation, no new value on deletion.
type ChangeFieldResponse struct {
	Field    string `json:"field"`
	OldValue string `json:"old_value"`
	NewValue string `json:"new_value"`
}

// ChangeRow is one stored history row in the shape GroupChanges folds. Each history
// table maps its own rows to this, so both read back the same way.
type ChangeRow struct {
	ChangeId    string
	Action      string
	Source      string
	BatchId     string
	FileName    string
	ActorUserId int
	ActorName   string
	ActorRole   string
	CreatedAt   string
	Field       ChangeFieldResponse
}

// GroupChanges folds rows into one entry per save (change id), keeping the order
// they arrive in -- the repositories return the newest save first, and each save's
// fields in the order they were written.
func GroupChanges(rows []ChangeRow) []ChangeEntryResponse {
	entries := []ChangeEntryResponse{}
	index := map[string]int{}

	for _, row := range rows {
		i, seen := index[row.ChangeId]
		if !seen {
			i = len(entries)
			index[row.ChangeId] = i
			entries = append(entries, ChangeEntryResponse{
				ChangeId:    row.ChangeId,
				Action:      row.Action,
				Source:      row.Source,
				BatchId:     row.BatchId,
				FileName:    row.FileName,
				ActorUserId: row.ActorUserId,
				ActorName:   row.ActorName,
				ActorRole:   row.ActorRole,
				CreatedAt:   row.CreatedAt,
				Fields:      []ChangeFieldResponse{},
			})
		}

		entries[i].Fields = append(entries[i].Fields, row.Field)
	}

	return entries
}
