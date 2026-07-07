package search

import "testing"

func TestClassifyFareBrand(t *testing.T) {
	cases := map[string]string{
		"Basic Economy":            "basic",
		"BASIC":                    "basic",
		"Economy":                  "standard",
		"":                         "standard",
		"Economy Flexible":         "flexible",
		"Economy Fully Refundable": "flexible",
		"Business Flexible":        "flexible",
	}
	for brand, want := range cases {
		if got := classifyFareBrand(brand); got != want {
			t.Errorf("classifyFareBrand(%q) = %q, want %q", brand, got, want)
		}
	}
}

func TestOfferMatchesFareSubtype(t *testing.T) {
	uaBasic := duffelOffer{
		Owner:  duffelOwner{IATACode: "UA"},
		Slices: []duffelOfferSlice{{FareBrandName: "Basic Economy"}},
	}
	uaMixedRoundTrip := duffelOffer{
		Owner: duffelOwner{IATACode: "UA"},
		Slices: []duffelOfferSlice{
			{FareBrandName: "Economy"},
			{FareBrandName: "Basic Economy"},
		},
	}
	deltaAny := duffelOffer{
		Owner:  duffelOwner{IATACode: "DL"},
		Slices: []duffelOfferSlice{{FareBrandName: "Basic Economy"}},
	}

	if !offerMatchesFareSubtype(uaBasic, "basic") {
		t.Error("UA Basic Economy should match subtype basic")
	}
	if offerMatchesFareSubtype(uaBasic, "standard") {
		t.Error("UA Basic Economy should not match subtype standard")
	}
	if offerMatchesFareSubtype(uaMixedRoundTrip, "standard") {
		t.Error("UA round trip with one basic slice should not match standard")
	}
	// The sub-tier filter is United-only: other airlines always pass.
	if !offerMatchesFareSubtype(deltaAny, "flexible") {
		t.Error("non-UA offer should always match regardless of subtype")
	}
}
