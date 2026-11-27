package industry

// IndustryRequest creates or renames an industry. Status defaults to active.
type IndustryRequest struct {
	Name   string `json:"name" validate:"required,max=100"`
	Status string `json:"status" validate:"omitempty,oneof=active inactive"`
}

type IndustryResponse struct {
	Id            int    `json:"id"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	CustomerCount int    `json:"customer_count"`
	BrandCount    int    `json:"brand_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// IndustryRequestFindAll lists industries by name. Status "" lists both.
type IndustryRequestFindAll struct {
	take   int
	skip   int
	search string
	Status string
}

func (r *IndustryRequestFindAll) SetSkip(skip int)        { r.skip = skip }
func (r *IndustryRequestFindAll) SetTake(take int)        { r.take = take }
func (r *IndustryRequestFindAll) GetSkip() int            { return r.skip }
func (r *IndustryRequestFindAll) GetTake() int            { return r.take }
func (r *IndustryRequestFindAll) SetSearch(search string) { r.search = search }
func (r *IndustryRequestFindAll) GetSearch() string       { return r.search }
