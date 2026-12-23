package brand

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesBrand "github.com/malikabdulaziz/tmn-backend/repositories/brand"
	repositoriesCustomer "github.com/malikabdulaziz/tmn-backend/repositories/customer"
	repositoriesIndustry "github.com/malikabdulaziz/tmn-backend/repositories/industry"
	servicesIndustry "github.com/malikabdulaziz/tmn-backend/services/industry"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
	"github.com/malikabdulaziz/tmn-backend/web"
	webBrand "github.com/malikabdulaziz/tmn-backend/web/brand"
)

type ServiceBrandImpl struct {
	DB *sql.DB
	repositoriesBrand.RepositoryBrandInterface
	RepositoryCustomer repositoriesCustomer.RepositoryCustomerInterface
	// RepositoryIndustry is the list a brand's industry is chosen from, the customers'
	// one (2026-11-27, in place of the free-text category).
	RepositoryIndustry repositoriesIndustry.RepositoryIndustryInterface
}

func NewServiceBrandImpl(
	db *sql.DB,
	repoBrand repositoriesBrand.RepositoryBrandInterface,
	repoCustomer repositoriesCustomer.RepositoryCustomerInterface,
	repoIndustry repositoriesIndustry.RepositoryIndustryInterface,
) ServiceBrandInterface {
	return &ServiceBrandImpl{DB: db, RepositoryBrandInterface: repoBrand, RepositoryCustomer: repoCustomer,
		RepositoryIndustry: repoIndustry}
}

func (s *ServiceBrandImpl) Create(ctx context.Context, request webBrand.CreateBrandRequest) webBrand.BrandResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	s.assertCustomerExists(ctx, tx, request.CustomerId)
	s.assertCodeFree(ctx, tx, request.Code, 0)
	industry := servicesIndustry.Resolve(ctx, tx, s.RepositoryIndustry, request.IndustryId, request.Industry, 0)

	created, err := s.RepositoryBrandInterface.Create(ctx, tx, models.Brand{
		Code: request.Code, CustomerId: request.CustomerId, Name: request.Name,
		IndustryId: industry.Id, Status: request.Status,
		AttentionTo: request.AttentionTo, JobTitle: request.JobTitle,
		ContactPhone: request.ContactPhone, ContactEmail: request.ContactEmail,
		PaymentTerms:    helpers.NormalizePaymentTerms(request.PaymentTerms),
		TermsConditions: helpers.NormalizePaymentTerms(request.TermsConditions),
	})
	helpers.PanicIfError(err)

	// Re-read so the response carries the joined customer name.
	return s.responseById(ctx, tx, created.Id)
}

func (s *ServiceBrandImpl) FindAll(ctx context.Context, request webBrand.BrandRequestFindAll) ([]webBrand.BrandResponse, int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	list, err := s.RepositoryBrandInterface.FindAll(ctx, tx, request.GetTake(), request.GetSkip(),
		request.GetOrderBy(), request.GetOrderDirection(), request.GetSearch(), request.CustomerId)
	helpers.PanicIfError(err)

	total, err := s.RepositoryBrandInterface.CountAll(ctx, tx, request.GetSearch(), request.CustomerId)
	helpers.PanicIfError(err)

	responses := make([]webBrand.BrandResponse, len(list))
	for i, item := range list {
		responses[i] = brandToResponse(item)
	}

	return responses, total
}

func (s *ServiceBrandImpl) FindById(ctx context.Context, id int) webBrand.BrandResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	return s.responseById(ctx, tx, id)
}

func (s *ServiceBrandImpl) Update(ctx context.Context, request webBrand.UpdateBrandRequest, id int) webBrand.BrandResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing, err := s.RepositoryBrandInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("brand not found"))
	}
	helpers.PanicIfError(err)

	s.assertCustomerExists(ctx, tx, request.CustomerId)
	s.assertCodeFree(ctx, tx, request.Code, id)
	industry := servicesIndustry.Resolve(ctx, tx, s.RepositoryIndustry, request.IndustryId, request.Industry, existing.IndustryId)

	existing.Code = request.Code
	existing.CustomerId = request.CustomerId
	existing.Name = request.Name
	existing.IndustryId = industry.Id
	existing.Industry = industry.Name
	existing.Status = request.Status
	existing.AttentionTo = request.AttentionTo
	existing.JobTitle = request.JobTitle
	existing.ContactPhone = request.ContactPhone
	existing.ContactEmail = request.ContactEmail
	existing.PaymentTerms = helpers.NormalizePaymentTerms(request.PaymentTerms)
	existing.TermsConditions = helpers.NormalizePaymentTerms(request.TermsConditions)

	_, err = s.RepositoryBrandInterface.Update(ctx, tx, existing)
	helpers.PanicIfError(err)

	return s.responseById(ctx, tx, id)
}

func (s *ServiceBrandImpl) Delete(ctx context.Context, id int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	_, err = s.RepositoryBrandInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("brand not found"))
	}
	helpers.PanicIfError(err)

	helpers.PanicIfError(s.RepositoryBrandInterface.Delete(ctx, tx, id))
}

func (s *ServiceBrandImpl) Template() ([]byte, error) {
	return spreadsheets.BuildTemplate("Brands", TemplateColumns)
}

func (s *ServiceBrandImpl) Export(ctx context.Context, search string) ([]byte, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer helpers.CommitOrRollback(tx)

	list, err := s.RepositoryBrandInterface.FindAll(ctx, tx, 100000, 0, "code", "ASC", search, 0)
	if err != nil {
		return nil, err
	}

	headers := make([]string, len(TemplateColumns))
	for i, col := range TemplateColumns {
		headers[i] = col.Header
	}

	rows := make([][]interface{}, len(list))
	for i, item := range list {
		rows[i] = []interface{}{item.Code, item.CustomerCode, item.Name, item.Industry, item.Status,
			item.AttentionTo, item.JobTitle, item.ContactPhone, item.ContactEmail, item.PaymentTerms,
			item.TermsConditions}
	}

	return spreadsheets.BuildExport("Brands", headers, rows)
}

// Import upserts by Brand Code, resolving the owning customer by Customer Code.
func (s *ServiceBrandImpl) Import(ctx context.Context, fileBytes []byte, fileType string) web.ImportResult {
	rows, err := spreadsheets.ParseSpreadsheet(fileBytes, fileType)
	if err == spreadsheets.ErrUnsupportedFileType {
		panic(exceptions.NewBadRequestError("Unsupported file type. Use xlsx or csv."))
	}
	helpers.PanicIfError(err)

	if len(rows) < 2 {
		panic(exceptions.NewBadRequestError("File must contain a header row and at least one data row."))
	}

	colMap := spreadsheets.MapHeaderColumns(rows[0], TemplateColumns)
	// A file from before 2026-11-27 heads the industry column "Category".
	if _, found := colMap["industry"]; !found {
		if legacy, ok := spreadsheets.MapHeaderColumns(rows[0], legacyCategoryColumn)["industry"]; ok {
			colMap["industry"] = legacy
		}
	}
	if missing := spreadsheets.MissingRequiredColumns(colMap, TemplateColumns); len(missing) > 0 {
		panic(exceptions.NewBadRequestError("Missing required column(s): " + strings.Join(missing, ", ")))
	}

	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	// The Industry column names an industry on the list (2026-11-27), matched ignoring
	// case and extra spaces, as on the customer file.
	industries, err := s.RepositoryIndustry.FindAll(ctx, tx, 100000, 0, "", "")
	helpers.PanicIfError(err)
	industryByName := servicesIndustry.ByName(industries)

	result := web.NewImportResult()
	type pending struct {
		brand    models.Brand
		existing bool
		id       int
	}
	var queue []pending
	seenCodes := map[string]int{}

	for i, row := range rows[1:] {
		rowNumber := i + 2

		code := spreadsheets.ColValue(row, colMap, "code")
		customerCode := spreadsheets.ColValue(row, colMap, "customer_code")
		name := spreadsheets.ColValue(row, colMap, "name")
		industry := spreadsheets.ColValue(row, colMap, "industry")
		status := strings.ToLower(spreadsheets.ColValue(row, colMap, "status"))
		attentionTo := spreadsheets.ColValue(row, colMap, "attention_to")
		jobTitle := spreadsheets.ColValue(row, colMap, "job_title")
		contactPhone := spreadsheets.ColValue(row, colMap, "contact_phone")
		contactEmail := spreadsheets.ColValue(row, colMap, "contact_email")
		paymentTerms := helpers.NormalizePaymentTerms(spreadsheets.ColValue(row, colMap, "payment_terms"))
		termsConditions := helpers.NormalizePaymentTerms(spreadsheets.ColValue(row, colMap, "terms_conditions"))

		if code == "" && customerCode == "" && name == "" && industry == "" && status == "" &&
			attentionTo == "" && jobTitle == "" && contactPhone == "" && contactEmail == "" && paymentTerms == "" && termsConditions == "" {
			continue
		}
		result.Rows++

		if code == "" {
			result.AddError(rowNumber, "Brand Code", "", "Brand Code is required")
			continue
		}
		if name == "" {
			result.AddError(rowNumber, "Brand Name", "", "Brand Name is required")
			continue
		}
		if customerCode == "" {
			result.AddError(rowNumber, "Customer Code", "", "Customer Code is required")
			continue
		}
		if status == "" {
			status = models.StatusActive
		}
		if !models.IsValidMasterDataStatus(status) {
			result.AddError(rowNumber, "Status", status, "Status must be active or inactive")
			continue
		}
		if contactError := brandContactError(attentionTo, jobTitle, contactPhone, contactEmail); contactError != "" {
			existingBrand, lookupErr := s.RepositoryBrandInterface.FindByCode(ctx, tx, code)

			// A brand that already carries a contact keeps it when the file leaves
			// these columns blank; only a new brand, or one still without a contact,
			// is refused.
			if lookupErr == sql.ErrNoRows || (lookupErr == nil && existingBrand.AttentionTo == "") {
				result.AddError(rowNumber, "Contact", "", contactError)
				continue
			}
		}

		if utf8.RuneCountInString(paymentTerms) > maxPaymentTermsLength {
			result.AddError(rowNumber, "Terms Of Payment", "",
				"Terms Of Payment must be at most "+strconv.Itoa(maxPaymentTermsLength)+" characters")
			continue
		}
		if utf8.RuneCountInString(termsConditions) > maxTermsConditionsLength {
			result.AddError(rowNumber, "Terms And Conditions", "",
				"Terms And Conditions must be at most "+strconv.Itoa(maxTermsConditionsLength)+" characters")
			continue
		}
		if firstRow, duplicate := seenCodes[code]; duplicate {
			result.AddError(rowNumber, "Brand Code", code,
				"Duplicate Brand Code in this file (also on row "+strconv.Itoa(firstRow)+")")
			continue
		}
		seenCodes[code] = rowNumber

		customer, err := s.RepositoryCustomer.FindByCode(ctx, tx, customerCode)
		if err == sql.ErrNoRows {
			result.AddError(rowNumber, "Customer Code", customerCode,
				"No customer with this code. Upload the customer file first.")
			continue
		}
		helpers.PanicIfError(err)

		item := pending{brand: models.Brand{
			Code: code, CustomerId: customer.Id, Name: name, Status: status,
			AttentionTo: attentionTo, JobTitle: jobTitle,
			ContactPhone: contactPhone, ContactEmail: contactEmail,
			PaymentTerms: paymentTerms, TermsConditions: termsConditions,
		}}

		existing, err := s.RepositoryBrandInterface.FindByCode(ctx, tx, code)
		found := err == nil
		if industry != "" {
			match, known := industryByName[servicesIndustry.LookupKey(industry)]
			if !known {
				result.AddError(rowNumber, "Industry", industry,
					"Not on the industry list. Use a name from the list, or ask an admin to add it")
				continue
			}
			// An inactive industry is not given to anyone new, but a brand that
			// already has it keeps it.
			if match.Status != models.StatusActive && !(found && existing.IndustryId == match.Id) {
				result.AddError(rowNumber, "Industry", industry, "This industry is inactive")
				continue
			}
			item.brand.IndustryId = match.Id
		}
		if found {
			item.existing = true
			item.id = existing.Id
			// A blank Terms Of Payment cell, or a file without the column (as every
			// file was before 2026-12-23), keeps what the brand has: an upload never
			// wipes terms set on the form. Reset them to the template on the form.
			if item.brand.PaymentTerms == "" {
				item.brand.PaymentTerms = existing.PaymentTerms
			}
			// The Terms And Conditions column follows the same rule (2026-12-23).
			if item.brand.TermsConditions == "" {
				item.brand.TermsConditions = existing.TermsConditions
			}
		} else if err != sql.ErrNoRows {
			helpers.PanicIfError(err)
		}

		queue = append(queue, item)
	}

	if result.HasErrors() {
		return *result
	}

	for _, item := range queue {
		if item.existing {
			item.brand.Id = item.id
			_, err := s.RepositoryBrandInterface.Update(ctx, tx, item.brand)
			helpers.PanicIfError(err)
			result.Updated++
			continue
		}

		_, err := s.RepositoryBrandInterface.Create(ctx, tx, item.brand)
		helpers.PanicIfError(err)
		result.Created++
	}

	result.Imported = true

	return *result
}

func (s *ServiceBrandImpl) responseById(ctx context.Context, tx *sql.Tx, id int) webBrand.BrandResponse {
	found, err := s.RepositoryBrandInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("brand not found"))
	}
	helpers.PanicIfError(err)

	return brandToResponse(found)
}

func (s *ServiceBrandImpl) assertCustomerExists(ctx context.Context, tx *sql.Tx, customerId int) {
	_, err := s.RepositoryCustomer.FindById(ctx, tx, customerId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewBadRequestError("customer not found"))
	}
	helpers.PanicIfError(err)
}

func (s *ServiceBrandImpl) assertCodeFree(ctx context.Context, tx *sql.Tx, code string, allowedId int) {
	existing, err := s.RepositoryBrandInterface.FindByCode(ctx, tx, code)
	if err == sql.ErrNoRows {
		return
	}
	helpers.PanicIfError(err)

	if existing.Id != allowedId {
		panic(exceptions.NewBadRequestError("brand code is already in use"))
	}
}

func brandToResponse(b models.Brand) webBrand.BrandResponse {
	return webBrand.BrandResponse{
		Id: b.Id, Code: b.Code, CustomerId: b.CustomerId, CustomerCode: b.CustomerCode,
		CustomerName: b.CustomerName, Name: b.Name, IndustryId: b.IndustryId, Industry: b.Industry,
		Status:      b.Status,
		AttentionTo: b.AttentionTo, JobTitle: b.JobTitle,
		ContactPhone: b.ContactPhone, ContactEmail: b.ContactEmail,
		PaymentTerms: b.PaymentTerms, TermsConditions: b.TermsConditions,
		CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
	}
}
