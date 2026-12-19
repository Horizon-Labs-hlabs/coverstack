package planner

import (
	"math"
	"slices"
)

// detail describes one value of an insurance that only makes sense for its
// category, such as the pension of a disability insurance. Amounts are cents,
// shares and growth rates are hundredths of a percent.
type detail struct {
	max     int64    // highest number
	options []string // a choice instead of a number
	text    int      // a short text of this length instead of a number
}

var (
	cents   = detail{max: maxCents}
	percent = detail{max: 100_00}
	yes     = detail{max: 1}
	year    = detail{max: 2200}
	count   = detail{max: 1_000_000}
	short   = detail{text: 20}
)

func choice(options ...string) detail { return detail{options: options} }

// Details lists the values per insurance category, plus those of a pension plan. web/src/lib/insurance.ts
// mirrors it and adds the order and the labels.
var Details = map[string]map[string]detail{
	"liability":  {"sum": cents, "persons": choice("single", "couple", "family")},
	"household":  {"sum": cents, "area": count, "no_underinsurance": yes},
	"building":   {"sum": cents, "area": count, "no_underinsurance": yes},
	"car":        {"car_cover": choice("liability", "partial", "full"), "sum": cents, "deductible_partial": cents, "deductible_full": cents, "sf_liability": short, "sf_full": short, "mileage": count},
	"disability": {"pension": cents, "until_year": year, "premium_growth": percent, "pension_growth": percent, "claim_growth": percent, "degree": percent},
	"life": {"life_type": choice("term", "endowment", "annuity"), "death_sum": cents, "payout_guaranteed": cents, "payout_expected": cents,
		"pension": cents, "until_year": year, "premium_growth": percent},
	"health": {"health_type": choice("public", "private", "supplement"), "extra_rate": percent, "outpatient": percent, "inpatient": percent, "dental": percent,
		"room": choice("single", "double", "multi"), "sick_pay": cents, "sick_pay_from": count, "hospital_day": cents, "employer_share": cents, "refund": cents, "relief": cents},
	"dental":   {"prosthesis": percent, "treatment": percent, "prophylaxis": cents, "start_limit": cents},
	"legal":    {"sum": cents, "waiting_months": count},
	"accident": {"base_sum": cents, "progression": {max: 1000_00}, "death_sum": cents, "pension": cents, "hospital_day": cents},
	"travel":   {"sum": cents, "trip_days": count},
	"pet":      {"sum": cents, "year_limit": cents, "share": percent},
	"other":    {"sum": cents},
	Retirement: {"pension_type": choice("riester", "ruerup", "depot", "company", "private"), "start_year": year, "balance": cents, "return": percent, "premium_growth": percent,
		"income": cents, "children": count, "children_before_2008": count, "children_until": year, "new_rules": yes, "tax_rate": percent, "employer_share": cents,
		"payout_guaranteed": cents, "pension_guaranteed": cents, "pension_expected": cents},
}

// validateDetails accepts only known values of the category. Numbers arrive as
// float64 from JSON and have to be whole.
func validateDetails(kind, category string, details *map[string]any) error {
	if *details == nil {
		*details = map[string]any{}
	}
	var known map[string]detail
	if kind == Insurance || kind == Saving && category == Retirement {
		known = Details[category]
	}
	for key, v := range *details {
		d, ok := known[key]
		if !ok {
			return bad("details", "unknown value")
		}
		switch v := v.(type) {
		case string:
			if d.text > 0 {
				if err := text("details", &v, d.text, true); err != nil {
					return err
				}
				(*details)[key] = v
			} else if !slices.Contains(d.options, v) {
				return bad("details", "unknown value")
			}
		case float64:
			if d.max == 0 || v != math.Trunc(v) || v < 0 || v > float64(d.max) {
				return bad("details", "out of range")
			}
		default:
			return bad("details", "unknown value")
		}
	}
	return nil
}
