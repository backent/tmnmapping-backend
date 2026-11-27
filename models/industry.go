package models

import "database/sql"

// Industry is what a customer does, chosen from a maintained list (2026-11-27) rather
// than typed, so one industry is spelled one way.
type Industry struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`

	// CustomerCount is how many customers use it. An industry in use cannot be
	// deleted, only set inactive.
	CustomerCount int    `json:"customer_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type NullAbleIndustry struct {
	Id            sql.NullInt64
	Name          sql.NullString
	Status        sql.NullString
	CustomerCount sql.NullInt64
	CreatedAt     sql.NullString
	UpdatedAt     sql.NullString
}

var IndustryTable = "industries"

func NullAbleIndustryToIndustry(n NullAbleIndustry) Industry {
	return Industry{
		Id:            int(n.Id.Int64),
		Name:          n.Name.String,
		Status:        n.Status.String,
		CustomerCount: int(n.CustomerCount.Int64),
		CreatedAt:     n.CreatedAt.String,
		UpdatedAt:     n.UpdatedAt.String,
	}
}
