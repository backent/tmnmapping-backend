package industry

import (
	"net/http"
	"strconv"

	"github.com/julienschmidt/httprouter"
	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	servicesIndustry "github.com/malikabdulaziz/tmn-backend/services/industry"
	"github.com/malikabdulaziz/tmn-backend/web"
	webIndustry "github.com/malikabdulaziz/tmn-backend/web/industry"
)

type ControllerIndustryInterface interface {
	Create(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	FindAll(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	FindById(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	Update(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	Delete(w http.ResponseWriter, r *http.Request, p httprouter.Params)
}

type ControllerIndustryImpl struct {
	service servicesIndustry.ServiceIndustryInterface
}

func NewControllerIndustryImpl(service servicesIndustry.ServiceIndustryInterface) ControllerIndustryInterface {
	return &ControllerIndustryImpl{service: service}
}

func (c *ControllerIndustryImpl) Create(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	request := r.Context().Value(helpers.ContextKey("industryRequest")).(webIndustry.IndustryRequest)
	resp := c.service.Create(r.Context(), request)
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusCreated, Data: resp})
}

// FindAll takes take, skip, search and status (active or inactive; omitted lists both).
func (c *ControllerIndustryImpl) FindAll(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	var request webIndustry.IndustryRequestFindAll
	web.SetPagination(&request, r)
	web.SetSearch(&request, r)
	request.Status = r.URL.Query().Get("status")

	list, total := c.service.FindAll(r.Context(), request)
	pagination := web.Pagination{Take: request.GetTake(), Skip: request.GetSkip(), Total: total}

	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: list, Extras: pagination})
}

func (c *ControllerIndustryImpl) FindById(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	resp := c.service.FindById(r.Context(), pathId(p))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

func (c *ControllerIndustryImpl) Update(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	request := r.Context().Value(helpers.ContextKey("industryRequest")).(webIndustry.IndustryRequest)
	resp := c.service.Update(r.Context(), request, pathId(p))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

func (c *ControllerIndustryImpl) Delete(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	c.service.Delete(r.Context(), pathId(p))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: "Industry deleted successfully"})
}

func pathId(p httprouter.Params) int {
	id, err := strconv.Atoi(p.ByName("id"))
	if err != nil {
		panic(exceptions.NewBadRequest("invalid industry id"))
	}

	return id
}
