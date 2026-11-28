package domain

import (
	"time"
)

type AffiliateLink struct {
	URL         string    `json:"url" validate:"required,url"`
	Name        string    `json:"name"`
	Enabled     bool      `json:"enabled"`
	LastVisited time.Time `json:"last_visited"`
	VisitCount  int       `json:"visit_count"`
	ErrorCount  int       `json:"error_count"`
}

func NewAffiliateLink(url, name string) *AffiliateLink {
	return &AffiliateLink{
		URL:     url,
		Name:    name,
		Enabled: true,
	}
}

func (a *AffiliateLink) MarkVisited() {
	a.LastVisited = time.Now()
	a.VisitCount++
}

func (a *AffiliateLink) MarkError() {
	a.ErrorCount++
}

func (a *AffiliateLink) IsHealthy() bool {
	if a.VisitCount == 0 {
		return true
	}
	errorRate := float64(a.ErrorCount) / float64(a.VisitCount)
	return errorRate < 0.5 // Less than 50% error rate
}