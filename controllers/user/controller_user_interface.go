package user

import (
	"net/http"

	"github.com/julienschmidt/httprouter"
)

type ControllerUserInterface interface {
	Create(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	FindAll(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	FindById(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	Update(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	Delete(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	QuotationOwners(w http.ResponseWriter, r *http.Request, p httprouter.Params)

	// Signatures (2026-11-12): an approver manages their own under /me/signature; an
	// admin manages anyone's under /users/:id/signature.
	UploadMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	RemoveMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	ServeMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	UploadSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	RemoveSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
	ServeSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params)
}
