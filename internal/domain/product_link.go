package domain

type ProductLink struct {
	URL        string `json:"url" validate:"required,url"`
	Name       string `json:"name"`
	Enabled    bool   `json:"enabled"`
	ClickCount int    `json:"click_count"`
}

func NewProductLink(url, name string) *ProductLink {
	return &ProductLink{
		URL:     url,
		Name:    name,
		Enabled: true,
	}
}

func (p *ProductLink) MarkClicked() {
	p.ClickCount++
}