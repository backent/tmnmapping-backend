package industry

import (
	"context"
	"database/sql"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesIndustry "github.com/malikabdulaziz/tmn-backend/repositories/industry"
)

// Resolve turns what a client sent into an industry on the list: the id, or for a
// client from before the list existed, a name. Nothing sent is no industry. Customers
// and brands both pick from this list (brands since 2026-11-27, migration 040).
//
// An inactive industry cannot be chosen, but a record that already has it keeps it
// (currentId), so a save does not fail over an untouched field.
func Resolve(ctx context.Context, tx *sql.Tx, repo repositoriesIndustry.RepositoryIndustryInterface,
	id int, name string, currentId int) models.Industry {
	var industry models.Industry
	var err error

	switch {
	case id > 0:
		industry, err = repo.FindById(ctx, tx, id)
	case strings.TrimSpace(name) != "":
		industry, err = repo.FindByName(ctx, tx, NormalizeName(name))
	default:
		return models.Industry{}
	}

	if err == sql.ErrNoRows {
		panic(exceptions.NewBadRequestError("that industry is not on the industry list"))
	}
	helpers.PanicIfError(err)

	if industry.Status != models.StatusActive && industry.Id != currentId {
		panic(exceptions.NewBadRequestError("\"" + industry.Name + "\" is inactive; choose another industry"))
	}

	return industry
}

// ByName indexes the list for a spreadsheet import, keyed by LookupKey.
func ByName(list []models.Industry) map[string]models.Industry {
	byName := make(map[string]models.Industry, len(list))
	for _, industry := range list {
		byName[LookupKey(industry.Name)] = industry
	}

	return byName
}

// LookupKey is how an imported name is matched to the list: ignoring case and extra
// spaces.
func LookupKey(name string) string {
	return strings.ToLower(NormalizeName(name))
}
