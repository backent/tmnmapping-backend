package models

// UserSignature is one uploaded signature image (2026-11-12).
//
// Rows are written once and never changed or deleted. A user's current signature is
// users.signature_id; an approved quotation keeps its own pointer
// (quotations.approved_signature_id), so replacing or removing a signature never
// alters a document that was already signed with it.
type UserSignature struct {
	Id               int
	UserId           int
	Content          []byte
	ContentType      string
	Width            int
	Height           int
	UploadedByUserId int
	CreatedAt        string
}

var UserSignatureTable = "user_signatures"
