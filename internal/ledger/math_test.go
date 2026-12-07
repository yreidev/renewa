package ledger

import (
	"testing"

	"github.com/renewa/renewa/internal/model"
)

func TestDecimalCurrencyAndConversion(t *testing.T) {
	minor, err := MajorToMinor("19.99", "USD")
	if err != nil || minor != 1999 {
		t.Fatalf("expected 1999 minor USD, got %d (err=%v)", minor, err)
	}
	if got := MinorToMajorString(1999, "USD"); got != "19.99" {
		t.Fatalf("expected 19.99, got %s", got)
	}

	jpyMinor, err := MajorToMinor("1500", "JPY")
	if err != nil || jpyMinor != 1500 {
		t.Fatalf("expected 1500 minor JPY, got %d (err=%v)", jpyMinor, err)
	}

	quotes := []RateQuote{
		{BaseCurrency: "USD", QuoteCurrency: "CNY", Rate: 7.20},
		{BaseCurrency: "USD", QuoteCurrency: "HKD", Rate: 7.80},
	}
	// $10.00 -> ¥72.00
	if cny := ConvertMinor(1000, "USD", "CNY", quotes); cny != 7200 {
		t.Fatalf("expected 7200 CNY minor, got %d", cny)
	}
	// HK$78.00 -> $10.00 -> ¥72.00 via USD cross rate
	if cross := ConvertMinor(7800, "HKD", "CNY", quotes); cross != 7200 {
		t.Fatalf("expected 7200 CNY minor from HK$78, got %d", cross)
	}
}

func TestMonthEndAnchoredCycleAdvancement(t *testing.T) {
	// Jan 31 + 1 month -> Feb 28 (non-leap 2026)
	feb := AdvanceRenewalDate("2026-01-31", "month", 1, 1, 31)
	if feb != "2026-02-28" {
		t.Fatalf("expected 2026-02-28, got %s", feb)
	}
	// Feb 28 anchored on day 31 + 1 month -> Mar 31
	mar := AdvanceRenewalDate(feb, "month", 1, 1, 31)
	if mar != "2026-03-31" {
		t.Fatalf("expected 2026-03-31, got %s", mar)
	}
	// Leap year 2028-01-31 + 1 month -> 2028-02-29
	leapFeb := AdvanceRenewalDate("2028-01-31", "month", 1, 1, 31)
	if leapFeb != "2028-02-29" {
		t.Fatalf("expected 2028-02-29, got %s", leapFeb)
	}
}

func TestVpsRemainingValueAndCostShares(t *testing.T) {
	unit := "year"
	cnt := 1
	start := "2026-01-01"
	next := "2027-01-01"
	asking := int64(40000) // ¥400.00
	askCur := "CNY"
	quotes := []RateQuote{{BaseCurrency: "USD", QuoteCurrency: "CNY", Rate: 7.20}}

	// Halfway through a 365-day cycle ($100.00/yr = ¥720.00/yr)
	val := CalculateVpsRemainingValue(
		10000, "USD", "recurring", &unit, &cnt, &start, &next,
		"2026-07-02", "CNY", quotes, &asking, &askCur,
	)
	if !val.IsCalculable || val.IsExpired {
		t.Fatalf("expected calculable non-expired valuation, got %+v", val)
	}
	if val.TotalCycleDays != 365 || val.RemainingDays != 183 {
		t.Fatalf("unexpected days: total=%d rem=%d", val.TotalCycleDays, val.RemainingDays)
	}
	if val.RemainingValueMinor <= 4900 || val.RemainingValueMinor >= 5100 {
		t.Fatalf("expected ~$50 remaining value, got %d", val.RemainingValueMinor)
	}
	if val.PremiumDeltaPrimaryMinor == nil || *val.PremiumDeltaPrimaryMinor <= 0 {
		t.Fatalf("expected positive premium delta for ¥400 asking price vs ~¥361 remaining value")
	}

	shares := []model.AssetCostShare{
		{ID: "cs1", MemberName: "A", ShareAmountMinor: 2200, Currency: "CNY", PaidStatus: "paid"},
		{ID: "cs2", MemberName: "B", ShareAmountMinor: 2200, Currency: "CNY", PaidStatus: "pending"},
	}
	cs := CalculateCostShareSummary(9300, "HKD", "CNY", quotes, shares)
	if cs.PaidSharedPrimaryMinor != 2200 || cs.UnpaidSharedPrimaryMinor != 2200 {
		t.Fatalf("unexpected paid/unpaid breakdown: %+v", cs)
	}
	if cs.NetOwnerPrimaryMinor >= cs.GrossPrimaryMinor {
		t.Fatalf("expected net owner cost < gross cost")
	}

	if masked := MaskIPAddress("173.242.115.88"); masked == "173.242.115.88" || masked == "" {
		t.Fatalf("expected masked IPv4, got %q", masked)
	}
}
