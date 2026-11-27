package models

import "database/sql"

// Industry is what a customer or a brand does, chosen from a maintained list
// (2026-11-27; brands too since migration 040, in place of their free-text category)
// rather than typed, so one industry is spelled one way.
type Industry struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`

	// CustomerCount is how many customers use it. An industry in use cannot be
	// deleted, only set inactive.
	CustomerCount int `json:"customer_count"`
	// BrandCount is how many brands use it, under the same rule.
	BrandCount int    `json:"brand_count"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type NullAbleIndustry struct {
	Id            sql.NullInt64
	Name          sql.NullString
	Status        sql.NullString
	CustomerCount sql.NullInt64
	BrandCount    sql.NullInt64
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
		BrandCount:    int(n.BrandCount.Int64),
		CreatedAt:     n.CreatedAt.String,
		UpdatedAt:     n.UpdatedAt.String,
	}
}
