package user

import (
	"io"
	"net/http"
	"strconv"

	"github.com/julienschmidt/httprouter"
	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	servicesUser "github.com/malikabdulaziz/tmn-backend/services/user"
	"github.com/malikabdulaziz/tmn-backend/web"
)

func (c *ControllerUserImpl) UploadMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	actorId := actingUserId(r)
	resp := c.service.UploadSignature(r.Context(), actorId, readSignatureUpload(w, r), actorId)
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

func (c *ControllerUserImpl) RemoveMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	c.service.RemoveSignature(r.Context(), actingUserId(r))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: "Signature removed"})
}

func (c *ControllerUserImpl) ServeMySignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	writeSignature(w, c.service.SignatureImage(r.Context(), actingUserId(r)))
}

func (c *ControllerUserImpl) UploadSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	resp := c.service.UploadSignature(r.Context(), userIdParam(p), readSignatureUpload(w, r), actingUserId(r))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: resp})
}

func (c *ControllerUserImpl) RemoveSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	c.service.RemoveSignature(r.Context(), userIdParam(p))
	helpers.ReturnReponseJSON(w, web.WebResponse{Status: "OK", Code: http.StatusOK, Data: "Signature removed"})
}

func (c *ControllerUserImpl) ServeSignature(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
	writeSignature(w, c.service.SignatureImage(r.Context(), userIdParam(p)))
}

func userIdParam(p httprouter.Params) int {
	id, err := strconv.Atoi(p.ByName("id"))
	if err != nil {
		panic(exceptions.NewBadRequest("invalid user id"))
	}

	return id
}

// readSignatureUpload reads the "file" field of a multipart upload, refusing anything
// over the size cap before it is buffered in full.
func readSignatureUpload(w http.ResponseWriter, r *http.Request) []byte {
	r.Body = http.MaxBytesReader(w, r.Body, servicesUser.MaxSignatureUploadBytes+(64<<10))
	if err := r.ParseMultipartForm(servicesUser.MaxSignatureUploadBytes); err != nil {
		panic(exceptions.NewBadRequestError("the signature image must be 2 MB or smaller"))
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		panic(exceptions.NewBadRequestError("no file was sent under the field name 'file'"))
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, servicesUser.MaxSignatureUploadBytes+1))
	if err != nil {
		panic(exceptions.NewBadRequestError("could not read the uploaded file"))
	}

	return content
}

// writeSignature serves a user's current signature. It changes whenever they upload
// a new one, so it is not cached.
func writeSignature(w http.ResponseWriter, content []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
