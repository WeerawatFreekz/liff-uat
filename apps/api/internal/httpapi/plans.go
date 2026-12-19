package httpapi

// The packages and which one costs a shop least. The website shows the same
// numbers (apps/site/src/plans.ts); plans_test.go fails when they differ.
// Rules: docs/website/concept.md section 6.

import "math"

type plan struct {
	Name  string
	Price int // baht a month, before VAT
	Quota int // claims a month
}

var plans = []plan{
	{"Starter", 199, 100},
	{"Lite", 490, 300},
	{"Plus", 990, 500},
	{"Basic", 1990, 1500},
	{"Business", 3490, 3000},
	{"Professional", 7990, 10000},
}

// over: baht for a claim above the quota, the plan's own average.
func (p plan) over() float64 { return math.Round(float64(p.Price)/float64(p.Quota)*100) / 100 }

func (p plan) bill(n int) float64 { return float64(p.Price) + float64(max(n-p.Quota, 0))*p.over() }

type planOffer struct {
	Name  string  `json:"name"`
	Price int     `json:"price"` // baht a month, before VAT
	Quota int     `json:"quota"`
	Total float64 `json:"total"` // the month's bill at that use, before VAT
}

// bestPlan: the lowest bill among the plans that can take n claims a month (a
// shop may go over by its quota once more); on a tie the bigger plan. Never
// more than the next plan would cost. nil = more than any plan takes.
func bestPlan(n int) *planOffer {
	var best *planOffer
	for i, p := range plans {
		if n > 2*p.Quota {
			continue
		}
		total := p.bill(n)
		if i+1 < len(plans) {
			total = min(total, plans[i+1].bill(n))
		}
		if best == nil || total <= best.Total+0.001 {
			best = &planOffer{p.Name, p.Price, p.Quota, math.Round(total*100) / 100}
		}
	}
	return best
}
