// Package industry maintains the list a customer's industry is chosen from
// (2026-11-27). It replaced a free-text field, so the same industry could no longer be
// typed several ways.
package industry

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesIndustry "github.com/malikabdulaziz/tmn-backend/repositories/industry"
	webIndustry "github.com/malikabdulaziz/tmn-backend/web/industry"
)

type ServiceIndustryImpl struct {
	DB *sql.DB
	repositoriesIndustry.RepositoryIndustryInterface
}

func NewServiceIndustryImpl(db *sql.DB, repo repositoriesIndustry.RepositoryIndustryInterface) ServiceIndustryInterface {
	return &ServiceIndustryImpl{DB: db, RepositoryIndustryInterface: repo}
}

// NormalizeName trims a name and collapses the spaces inside it, so "Food  &  Beverage "
// and "Food & Beverage" are one name. Case is kept as typed; uniqueness ignores it.
func NormalizeName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

func (s *ServiceIndustryImpl) Create(ctx context.Context, request webIndustry.IndustryRequest) webIndustry.IndustryResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	name := s.assertNameFree(ctx, tx, request.Name, 0)

	created, err := s.RepositoryIndustryInterface.Create(ctx, tx, models.Industry{
		Name: name, Status: statusOrActive(request.Status),
	})
	helpers.PanicIfError(err)

	return toResponse(created)
}

func (s *ServiceIndustryImpl) FindAll(ctx context.Context, request webIndustry.IndustryRequestFindAll) ([]webIndustry.IndustryResponse, int) {
	if request.Status != "" && !models.IsValidMasterDataStatus(request.Status) {
		panic(exceptions.NewBadRequestError("status must be active or inactive"))
	}

	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	list, err := s.RepositoryIndustryInterface.FindAll(ctx, tx, request.GetTake(), request.GetSkip(),
		request.GetSearch(), request.Status)
	helpers.PanicIfError(err)

	total, err := s.RepositoryIndustryInterface.CountAll(ctx, tx, request.GetSearch(), request.Status)
	helpers.PanicIfError(err)

	responses := make([]webIndustry.IndustryResponse, len(list))
	for i, item := range list {
		responses[i] = toResponse(item)
	}

	return responses, total
}

func (s *ServiceIndustryImpl) FindById(ctx context.Context, id int) webIndustry.IndustryResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	return toResponse(s.mustFind(ctx, tx, id))
}

// Update renames an industry or changes its status. Every customer on it follows the
// new name, which is how a misspelling already in use is corrected.
func (s *ServiceIndustryImpl) Update(ctx context.Context, request webIndustry.IndustryRequest, id int) webIndustry.IndustryResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing := s.mustFind(ctx, tx, id)
	existing.Name = s.assertNameFree(ctx, tx, request.Name, id)
	existing.Status = statusOrActive(request.Status)

	updated, err := s.RepositoryIndustryInterface.Update(ctx, tx, existing)
	helpers.PanicIfError(err)

	return toResponse(updated)
}

// Delete removes an industry nobody uses. One in use is refused with how many
// customers and brands hold it: set it inactive instead, or move them first.
func (s *ServiceIndustryImpl) Delete(ctx context.Context, id int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing := s.mustFind(ctx, tx, id)
	if users := usersOf(existing); users != "" {
		verb := "use"
		if existing.CustomerCount+existing.BrandCount == 1 {
			verb = "uses"
		}
		panic(exceptions.NewBadRequestError(users + " " + verb +
			" this industry. Set it inactive instead, or move them to another industry first"))
	}

	helpers.PanicIfError(s.RepositoryIndustryInterface.Delete(ctx, tx, id))
}

// usersOf says who holds an industry: "3 customers", "1 brand", "2 customers and
// 1 brand". Empty when nobody does.
func usersOf(i models.Industry) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return strconv.Itoa(n) + " " + many
	}

	var parts []string
	if i.CustomerCount > 0 {
		parts = append(parts, count(i.CustomerCount, "customer", "customers"))
	}
	if i.BrandCount > 0 {
		parts = append(parts, count(i.BrandCount, "brand", "brands"))
	}

	return strings.Join(parts, " and ")
}

func (s *ServiceIndustryImpl) mustFind(ctx context.Context, tx *sql.Tx, id int) models.Industry {
	found, err := s.RepositoryIndustryInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("industry not found"))
	}
	helpers.PanicIfError(err)

	return found
}

// assertNameFree normalises name and refuses one another industry already has, in any
// case, so "food & beverage" cannot sit beside "Food & Beverage".
func (s *ServiceIndustryImpl) assertNameFree(ctx context.Context, tx *sql.Tx, name string, allowedId int) string {
	name = NormalizeName(name)
	if name == "" {
		panic(exceptions.NewBadRequestError("industry name is required"))
	}

	existing, err := s.RepositoryIndustryInterface.FindByName(ctx, tx, name)
	if err == sql.ErrNoRows {
		return name
	}
	helpers.PanicIfError(err)

	if existing.Id != allowedId {
		panic(exceptions.NewBadRequestError("\"" + existing.Name + "\" is already in the industry list"))
	}

	return name
}

func statusOrActive(status string) string {
	if status == "" {
		return models.StatusActive
	}

	return status
}

func toResponse(i models.Industry) webIndustry.IndustryResponse {
	return webIndustry.IndustryResponse{
		Id: i.Id, Name: i.Name, Status: i.Status, CustomerCount: i.CustomerCount,
		BrandCount: i.BrandCount,
		CreatedAt:  i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
}
