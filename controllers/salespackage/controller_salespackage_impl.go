package salespackage

import (
	"net/http"
	"strconv"
	"time"

	"github.com/julienschmidt/httprouter"
	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/middlewares"
	servicesSalesPackage "github.com/malikabdulaziz/tmn-backend/services/salespackage"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
	"github.com/malikabdulaziz/tmn-backend/web"
	webSalesPackage "github.com/malikabdulaziz/tmn-backend/web/salespackage"
)

type ControllerSalesPackageImpl struct {
	service servicesSalesPackage.ServiceSalesPackageInterface
}

func NewControllerSalesPackageImpl(service servicesSalesPackage.ServiceSalesPackageInterface) ControllerSalesPackageInterface {
	return &ControllerSalesPackageImpl{service: service}
}

// actorOf reads the caller's identity and role, both put on the context by
// RequireAuth. No package changes without recording who changed it.
func actorOf(r *http.Request) servicesSalesPackage.Actor {
	rawId, ok := r.Context().Value(middlewares.ContextKeyUserId).(string)
	if !ok {
		panic(exceptions.NewUnAuthorized("authorization required"))
	}

	id, err := strconv.Atoi(rawId)
	helpers.PanicIfError(err)

	role, _ := r.Context().Value(middlewares.ContextKeyUserRole).(string)

	return servicesSalesPackage.Actor{UserId: id, Role: role}
}

// Create handles POST /sales-packages
func (c *ControllerSalesPackageImpl) Create(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	request := r.Context().Value(helpers.ContextKey("createSalesPackageRequest")).(webSalesPackage.CreateSalesPackageRequest)
	resp := c.service.Create(r.Context(), request, actorOf(r))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusCreated, Data: resp})
}

// FindAll handles GET /sales-packages
func (c *ControllerSalesPackageImpl) FindAll(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	var request webSalesPackage.SalesPackageRequestFindAll
	web.SetPagination(&request, r)
	web.SetOrder(&request, r)
	list, total := c.service.FindAll(r.Context(), request)
	pagination := web.Pagination{Take: request.GetTake(), Skip: request.GetSkip(), Total: total}
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: list, Extras: pagination})
}

// FindById handles GET /sales-packages/:id
func (c *ControllerSalesPackageImpl) FindById(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	id, err := strconv.Atoi(p.ByName("id"))
	if err != nil {
		panic(exceptions.NewBadRequest("invalid sales package id"))
	}
	resp := c.service.FindById(r.Context(), id)
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

// Update handles PUT /sales-packages/:id
func (c *ControllerSalesPackageImpl) Update(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	id := r.Context().Value(helpers.ContextKey("salesPackageId")).(int)
	request := r.Context().Value(helpers.ContextKey("updateSalesPackageRequest")).(webSalesPackage.UpdateSalesPackageRequest)
	resp := c.service.Update(r.Context(), request, id, actorOf(r))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

// Delete handles DELETE /sales-packages/:id
func (c *ControllerSalesPackageImpl) Delete(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	id, err := strconv.Atoi(p.ByName("id"))
	if err != nil {
		panic(exceptions.NewBadRequest("invalid sales package id"))
	}
	c.service.Delete(r.Context(), id, actorOf(r))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: "Sales package deleted successfully"})
}

// Import handles POST /sales-packages-import
func (c *ControllerSalesPackageImpl) Import(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	fileBytes, ext, fileName := spreadsheets.ReadNamedUpload(r)

	responses := c.service.Import(r.Context(), fileBytes, ext, fileName, actorOf(r))

	helpers.ReturnReponseJSON(w, web.WebResponse{
		Status: "OK",
		Code:   http.StatusCreated,
		Data:   responses,
	})
}

// Export handles GET /sales-packages-export
func (c *ControllerSalesPackageImpl) Export(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	search := r.URL.Query().Get("search")

	excelBytes, err := c.service.Export(r.Context(), search)
	helpers.PanicIfError(err)

	filename := "SalesPackage_Export_" + time.Now().Format("02-01-2006") + ".xlsx"

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.Header().Set("Content-Length", strconv.Itoa(len(excelBytes)))
	w.WriteHeader(http.StatusOK)
	w.Write(excelBytes)
}

// FindChanges handles GET /sales-packages/:id/changes: who changed the package, when,
// and from what to what, one entry per save, newest first.
func (c *ControllerSalesPackageImpl) FindChanges(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	id, err := strconv.Atoi(p.ByName("id"))
	if err != nil {
		panic(exceptions.NewBadRequest("invalid sales package id"))
	}

	take, skip := web.ChangePagination(r)
	list, total := c.service.FindChanges(r.Context(), id, take, skip)
	pagination := web.Pagination{Take: take, Skip: skip, Total: total}
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: list, Extras: pagination})
}
