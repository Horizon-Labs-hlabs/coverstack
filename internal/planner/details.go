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
	long    = detail{text: 120}
)

func choice(options ...string) detail { return detail{options: options} }

// Details lists the values per insurance category, plus those of investments. web/src/lib/insurance.ts
// mirrors it and adds the order and the labels.
var Details = map[string]map[string]detail{
	"liability":  {"sum": cents, "persons": choice("single", "couple", "family")},
	"household":  {"sum": cents, "area": count, "no_underinsurance": yes, "elemental": yes, "gross_negligence": yes, "bike_sum": cents},
	"building":   {"value_basis": choice("value1914", "area", "sum"), "value_1914": count, "sum": cents, "area": count, "build_year": year, "no_underinsurance": yes, "elemental": yes, "gross_negligence": yes},
	"car":        {"car_cover": choice("liability", "partial", "full"), "sum": cents, "deductible_partial": cents, "deductible_full": cents, "sf_liability": short, "sf_full": short, "mileage": count, "drivers": choice("self", "partner", "family", "any"), "plate": short},
	"disability": {"disability_type": choice("occupation", "service", "incapacity", "ability"), "pays_until_year": year, "deferral_months": count, "gross_premium": cents, "pension": cents, "until_year": year, "premium_growth": percent, "pension_growth": percent, "claim_growth": percent, "degree": percent},
	"life": {"life_type": choice("term", "endowment", "annuity"), "death_sum": cents, "payout_guaranteed": cents, "payout_expected": cents,
		"pension": cents, "until_year": year, "premium_growth": percent, "sum_course": choice("level", "falling"), "gross_premium": cents, "surrender": cents,
		"annuity_factor": cents, "contract_year": year, "beneficiary": long},
	"care": {"care_type": choice("daily", "cost", "pension"), "care_5": cents, "care_4": cents, "care_3": cents, "care_2": cents, "care_1": cents, "subsidized": yes,
		"waiting_months": count, "premium_growth": percent},
	"health": {"health_type": choice("public", "private", "supplement"), "extra_rate": percent, "outpatient": percent, "inpatient": percent, "dental": percent,
		"room": choice("single", "double", "multi"), "sick_pay": cents, "sick_pay_from": count, "hospital_day": cents, "employer_share": cents, "refund": cents, "relief": cents},
	"dental":   {"prosthesis": percent, "treatment": percent, "prophylaxis": cents, "start_limit": cents, "waiting_months": count},
	"legal":    {"sum": cents, "waiting_months": count},
	"accident": {"base_sum": cents, "progression": {max: 1000_00}, "death_sum": cents, "pension": cents, "hospital_day": cents},
	"travel":   {"sum": cents, "trip_days": count, "region": choice("world", "world_no_us", "europe")},
	"pet":      {"pet_type": choice("liability", "surgery", "full"), "fee_rate": choice("1", "2", "3", "4"), "sum": cents, "year_limit": cents, "share": percent},
	"other":    {"sum": cents},
	Retirement: {"pension_type": choice("riester", "ruerup", "depot", "company", "private"), "start_year": year, "balance": cents, "return": percent, "premium_growth": percent,
		"income": cents, "children": count, "older_children": count, "children_until": year, "new_rules": yes, "via_partner": yes, "partner_payment": cents, "tax_rate": percent, "employer_share": cents,
		"payout_guaranteed": cents, "pension_guaranteed": cents, "pension_expected": cents,
		"guarantee": choice("none", "80", "100"), "company_type": choice("direct", "fund", "pension_fund", "support", "promise"), "cost": percent, "annuity_factor": cents,
		"contract_year": year, "beneficiary": long},
	"etf":              {"isin": short, "income_use": choice("acc", "dist"), "cost": percent, "balance": cents, "return": percent, "employer_share": cents, "goal": cents, "goal_year": year},
	"savings":          {"balance": cents, "interest": percent, "goal": cents, "goal_year": year},
	"building_society": {"target_sum": cents, "balance": cents, "interest": percent, "min_share": percent, "loan_interest": percent, "employer_share": cents, "allotment_year": year},
	otherSaving:        {"isin": short, "balance": cents, "return": percent, "goal": cents, "goal_year": year},
}

// otherSaving keeps "other" investments apart from "other" insurances.
const otherSaving = "other_saving"

// validateDetails accepts only known values of the category. Numbers arrive as
// float64 from JSON and have to be whole.
func validateDetails(kind, category string, details *map[string]any) error {
	if *details == nil {
		*details = map[string]any{}
	}
	var known map[string]detail
	switch {
	case kind == Saving && category == "other":
		known = Details[otherSaving]
	case kind == Insurance || kind == Saving:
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
