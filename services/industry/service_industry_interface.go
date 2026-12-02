package industry

import (
	"context"

	webIndustry "github.com/malikabdulaziz/tmn-backend/web/industry"
)

type ServiceIndustryInterface interface {
	Create(ctx context.Context, request webIndustry.IndustryRequest) webIndustry.IndustryResponse
	FindAll(ctx context.Context, request webIndustry.IndustryRequestFindAll) ([]webIndustry.IndustryResponse, int)
	FindById(ctx context.Context, id int) webIndustry.IndustryResponse
	Update(ctx context.Context, request webIndustry.IndustryRequest, id int) webIndustry.IndustryResponse
	Delete(ctx context.Context, id int)
}
