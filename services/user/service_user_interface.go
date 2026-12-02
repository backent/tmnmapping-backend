package user

import (
	"context"

	webUser "github.com/malikabdulaziz/tmn-backend/web/user"
)

// ServiceUserInterface manages user accounts. Every method that can change or remove
// an account takes the acting user's id so the service can refuse the operations that
// would lock the caller — or everyone — out of the admin role.
type ServiceUserInterface interface {
	Create(ctx context.Context, request webUser.CreateUserRequest) webUser.UserResponse
	FindAll(ctx context.Context, request webUser.UserRequestFindAll) ([]webUser.UserResponse, int)
	FindById(ctx context.Context, id int) webUser.UserResponse
	Update(ctx context.Context, request webUser.UpdateUserRequest, id int, actorId int) webUser.UserResponse
	Delete(ctx context.Context, id int, actorId int)
	// QuotationOwners lists who may own a quotation or be a brand's PIC, for the
	// pickers in the quotation wizard and the sales assignment form.
	QuotationOwners(ctx context.Context) []webUser.QuotationOwnerResponse

	// Signatures (2026-11-12). Each upload is stored as a new image and becomes the
	// user's current signature; approved quotations keep the one they were signed with.
	UploadSignature(ctx context.Context, userId int, content []byte, actorId int) webUser.SignatureResponse
	RemoveSignature(ctx context.Context, userId int)
	// SignatureImage returns the user's current signature as PNG bytes.
	SignatureImage(ctx context.Context, userId int) []byte
}
