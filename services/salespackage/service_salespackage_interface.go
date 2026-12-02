package salespackage

import (
	"context"

	"github.com/malikabdulaziz/tmn-backend/web"
	webSalesPackage "github.com/malikabdulaziz/tmn-backend/web/salespackage"
)

type ServiceSalesPackageInterface interface {
	// Create, Update, Delete and Import record who changed what in the package's
	// history, in the same transaction as the change (2026-11-26).
	Create(ctx context.Context, request webSalesPackage.CreateSalesPackageRequest, actor Actor) webSalesPackage.SalesPackageResponse
	FindAll(ctx context.Context, request webSalesPackage.SalesPackageRequestFindAll) ([]webSalesPackage.SalesPackageResponse, int)
	FindById(ctx context.Context, id int) webSalesPackage.SalesPackageResponse
	Update(ctx context.Context, request webSalesPackage.UpdateSalesPackageRequest, id int, actor Actor) webSalesPackage.SalesPackageResponse
	Delete(ctx context.Context, id int, actor Actor)
	Import(ctx context.Context, fileBytes []byte, fileType string, fileName string, actor Actor) []webSalesPackage.SalesPackageResponse

	// FindChanges is one package's history, one entry per save, newest first.
	FindChanges(ctx context.Context, id int, take int, skip int) ([]web.ChangeEntryResponse, int)
	Export(ctx context.Context, search string) ([]byte, error)
}
