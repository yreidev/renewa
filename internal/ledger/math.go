package ledger

import (
	"fmt"
	"math"
	"net/netip"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/model"
	"github.com/shopspring/decimal"
)

var zeroDecimalCurrencies = map[string]int32{
	"JPY": 0, "KRW": 0, "VND": 0, "CLP": 0, "ISK": 0,
	"BHD": 3, "KWD": 3, "OMR": 3,
}

var currencySymbols = map[string]string{
	"CNY": "¥", "USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥",
	"HKD": "HK$", "TWD": "NT$", "SGD": "S$", "CAD": "CA$", "AUD": "A$",
	"KRW": "₩", "CHF": "CHF ", "TRY": "₺", "RUB": "₽", "INR": "₹",
}

// CurrencyDecimals returns the ISO 4217 minor unit decimal count (default 2).
func CurrencyDecimals(code string) int32 {
	c := strings.ToUpper(strings.TrimSpace(code))
	if d, ok := zeroDecimalCurrencies[c]; ok {
		return d
	}
	return 2
}

// MajorToMinor converts a decimal string like "19.99" into minor units (e.g. 1999).
func MajorToMinor(majorStr, currency string) (int64, error) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(majorStr, ",", ""))
	if cleaned == "" {
		return 0, nil
	}
	d, err := decimal.NewFromString(cleaned)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q: %w", majorStr, err)
	}
	dec := CurrencyDecimals(currency)
	scaled := d.Shift(dec).Round(0)
	return scaled.IntPart(), nil
}

// MinorToMajorString converts minor units back to an exact decimal string.
func MinorToMajorString(amountMinor int64, currency string) string {
	dec := CurrencyDecimals(currency)
	return decimal.NewFromInt(amountMinor).Shift(-dec).StringFixed(dec)
}

// FormatMoney formats minor units with symbol and fixed decimals.
func FormatMoney(amountMinor int64, currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	sym, ok := currencySymbols[code]
	if !ok {
		sym = code + " "
	}
	return sym + MinorToMajorString(amountMinor, code)
}

// RateQuote represents a single currency pair rate (1 Base = Rate Quote).
type RateQuote struct {
	BaseCurrency     string
	QuoteCurrency    string
	Rate             float64
	IsManualOverride bool
}

// ResolveRate finds the conversion rate from -> to using direct, inverse, or USD-cross quotes.
func ResolveRate(from, to string, quotes []RateQuote) decimal.Decimal {
	f := strings.ToUpper(strings.TrimSpace(from))
	t := strings.ToUpper(strings.TrimSpace(to))
	if f == "" || t == "" || f == t {
		return decimal.NewFromInt(1)
	}

	findDirect := func(base, quote string, manualOnly bool) (decimal.Decimal, bool) {
		for _, q := range quotes {
			if manualOnly && !q.IsManualOverride {
				continue
			}
			if !manualOnly && q.IsManualOverride {
				continue
			}
			if strings.EqualFold(q.BaseCurrency, base) && strings.EqualFold(q.QuoteCurrency, quote) && q.Rate > 0 {
				return decimal.NewFromFloat(q.Rate), true
			}
		}
		return decimal.Zero, false
	}

	lookupPair := func(base, quote string) (decimal.Decimal, bool) {
		if r, ok := findDirect(base, quote, true); ok {
			return r, true
		}
		if inv, ok := findDirect(quote, base, true); ok && !inv.IsZero() {
			return decimal.NewFromInt(1).DivRound(inv, 12), true
		}
		if r, ok := findDirect(base, quote, false); ok {
			return r, true
		}
		if inv, ok := findDirect(quote, base, false); ok && !inv.IsZero() {
			return decimal.NewFromInt(1).DivRound(inv, 12), true
		}
		return decimal.Zero, false
	}

	if r, ok := lookupPair(f, t); ok {
		return r
	}
	// Cross via USD
	if f != "USD" && t != "USD" {
		r1, ok1 := lookupPair(f, "USD")
		r2, ok2 := lookupPair("USD", t)
		if ok1 && ok2 {
			return r1.Mul(r2)
		}
	}
	return decimal.NewFromInt(1)
}

// ConvertMinor converts minor units from one currency to another respecting currency decimal scales.
func ConvertMinor(amountMinor int64, from, to string, quotes []RateQuote) int64 {
	f := strings.ToUpper(strings.TrimSpace(from))
	t := strings.ToUpper(strings.TrimSpace(to))
	if f == t || amountMinor == 0 {
		return amountMinor
	}
	rate := ResolveRate(f, t, quotes)
	fromDec := CurrencyDecimals(f)
	toDec := CurrencyDecimals(t)
	major := decimal.NewFromInt(amountMinor).Shift(-fromDec)
	convertedMinor := major.Mul(rate).Shift(toDec).Round(0)
	return convertedMinor.IntPart()
}

// ParseDate parses YYYY-MM-DD in UTC.
func ParseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(s))
}

// FormatDate formats a time.Time as YYYY-MM-DD.
func FormatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

// TodayInLocation returns YYYY-MM-DD in the configured timezone.
func TodayInLocation(loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format("2006-01-02")
}

// DaysBetween returns exact calendar days (to - from).
func DaysBetween(fromDate, toDate string) int {
	t1, err1 := ParseDate(fromDate)
	t2, err2 := ParseDate(toDate)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(math.Round(t2.Sub(t1).Hours() / 24))
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func addMonthsClamped(t time.Time, deltaMonths int, anchorDay int) time.Time {
	if anchorDay <= 0 {
		anchorDay = t.Day()
	}
	totalMonths := (t.Year()*12 + int(t.Month()) - 1) + deltaMonths
	year := totalMonths / 12
	monthIdx := totalMonths % 12
	if monthIdx < 0 {
		monthIdx += 12
		year--
	}
	month := time.Month(monthIdx + 1)
	maxDay := daysInMonth(year, month)
	day := anchorDay
	if day > maxDay {
		day = maxDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// AddCycle shifts dateStr forward (or backward if count < 0) preserving end-of-month anchorDay.
func AddCycle(dateStr, unit string, count int, anchorDay int) string {
	t, err := ParseDate(dateStr)
	if err != nil || count == 0 {
		return dateStr
	}
	if anchorDay <= 0 {
		anchorDay = t.Day()
	}
	switch strings.ToLower(unit) {
	case "day":
		return FormatDate(t.AddDate(0, 0, count))
	case "week":
		return FormatDate(t.AddDate(0, 0, count*7))
	case "month":
		return FormatDate(addMonthsClamped(t, count, anchorDay))
	case "quarter":
		return FormatDate(addMonthsClamped(t, count*3, anchorDay))
	case "year":
		return FormatDate(addMonthsClamped(t, count*12, anchorDay))
	default:
		return FormatDate(addMonthsClamped(t, count, anchorDay))
	}
}

// SubtractCycle shifts dateStr backward by count cycles.
func SubtractCycle(dateStr, unit string, count int, anchorDay int) string {
	return AddCycle(dateStr, unit, -count, anchorDay)
}

// AdvanceRenewalDate advances baseDate by at least minAdvances cycles.
func AdvanceRenewalDate(baseDate, unit string, cycleCount, minAdvances, anchorDay int) string {
	if cycleCount <= 0 {
		cycleCount = 1
	}
	if minAdvances <= 0 {
		minAdvances = 1
	}
	return AddCycle(baseDate, unit, cycleCount*minAdvances, anchorDay)
}

// NormalizeCycleAmounts returns (monthlyEquivalentMinor, yearlyEquivalentMinor) for an asset amount.
func NormalizeCycleAmounts(amountMinor int64, billingMode string, cycleUnit *string, cycleCount *int) (int64, int64) {
	if amountMinor <= 0 || billingMode == "free" || billingMode == "one_time" || cycleUnit == nil {
		return 0, 0
	}
	cnt := 1
	if cycleCount != nil && *cycleCount > 0 {
		cnt = *cycleCount
	}
	amt := decimal.NewFromInt(amountMinor)
	cDec := decimal.NewFromInt(int64(cnt))

	var yearly decimal.Decimal
	switch strings.ToLower(*cycleUnit) {
	case "day":
		yearly = amt.Mul(decimal.NewFromFloat(365.2425)).DivRound(cDec, 8)
	case "week":
		yearly = amt.Mul(decimal.NewFromFloat(365.2425 / 7.0)).DivRound(cDec, 8)
	case "month":
		yearly = amt.Mul(decimal.NewFromInt(12)).DivRound(cDec, 8)
	case "quarter":
		yearly = amt.Mul(decimal.NewFromInt(4)).DivRound(cDec, 8)
	case "year":
		yearly = amt.DivRound(cDec, 8)
	default:
		return 0, 0
	}
	monthly := yearly.DivRound(decimal.NewFromInt(12), 8)
	return monthly.Round(0).IntPart(), yearly.Round(0).IntPart()
}

// CalculateVpsRemainingValue computes exact remaining days, residual value, and asking price premium/discount.
func CalculateVpsRemainingValue(
	amountMinor int64,
	currency, billingMode string,
	cycleUnit *string,
	cycleCount *int,
	startedAt, nextRenewalAt *string,
	asOfDate, primaryCurrency string,
	quotes []RateQuote,
	askingPriceMinor *int64,
	askingCurrency *string,
) model.VpsRemainingValueResult {
	origCur := strings.ToUpper(strings.TrimSpace(currency))
	primCur := strings.ToUpper(strings.TrimSpace(primaryCurrency))
	rateDec := ResolveRate(origCur, primCur, quotes)
	rateFloat, _ := rateDec.Round(6).Float64()

	var askingPrim *int64
	if askingPriceMinor != nil {
		askCur := primCur
		if askingCurrency != nil && strings.TrimSpace(*askingCurrency) != "" {
			askCur = strings.ToUpper(strings.TrimSpace(*askingCurrency))
		}
		v := ConvertMinor(*askingPriceMinor, askCur, primCur, quotes)
		askingPrim = &v
	}

	if nextRenewalAt == nil || *nextRenewalAt == "" || billingMode == "free" || billingMode == "one_time" || cycleUnit == nil || *cycleUnit == "" {
		return model.VpsRemainingValueResult{
			IsCalculable:            false,
			IsExpired:               false,
			AsOfDate:                asOfDate,
			NextRenewalAt:           nextRenewalAt,
			OriginalCurrency:        origCur,
			PrimaryCurrency:         primCur,
			ExchangeRate:            rateFloat,
			AskingPricePrimaryMinor: askingPrim,
		}
	}

	cnt := 1
	if cycleCount != nil && *cycleCount > 0 {
		cnt = *cycleCount
	}
	anchor := 0
	if startedAt != nil && *startedAt != "" {
		if st, err := ParseDate(*startedAt); err == nil {
			anchor = st.Day()
		}
	}
	cycleStart := SubtractCycle(*nextRenewalAt, *cycleUnit, cnt, anchor)
	totalDays := DaysBetween(cycleStart, *nextRenewalAt)
	if totalDays < 1 {
		totalDays = 1
	}

	rawRem := DaysBetween(asOfDate, *nextRenewalAt)
	isExpired := rawRem <= 0
	remDays := rawRem
	if remDays < 0 {
		remDays = 0
	}
	effDays := remDays
	if effDays > totalDays {
		effDays = totalDays
	}

	ratioDec := decimal.NewFromInt(int64(effDays)).DivRound(decimal.NewFromInt(int64(totalDays)), 6)
	ratioFloat, _ := ratioDec.Float64()

	var remMinor, remPrimMinor int64
	if !isExpired {
		remMinor = decimal.NewFromInt(amountMinor).
			Mul(decimal.NewFromInt(int64(effDays))).
			DivRound(decimal.NewFromInt(int64(totalDays)), 0).
			IntPart()
		remPrimMinor = ConvertMinor(remMinor, origCur, primCur, quotes)
	}

	var premDelta *int64
	var premPct *float64
	if askingPrim != nil {
		d := *askingPrim - remPrimMinor
		premDelta = &d
		if remPrimMinor > 0 {
			pct, _ := decimal.NewFromInt(d).
				Mul(decimal.NewFromInt(100)).
				DivRound(decimal.NewFromInt(remPrimMinor), 2).
				Float64()
			premPct = &pct
		}
	}

	return model.VpsRemainingValueResult{
		IsCalculable:               true,
		IsExpired:                  isExpired,
		AsOfDate:                   asOfDate,
		CycleStartDate:             &cycleStart,
		NextRenewalAt:              nextRenewalAt,
		TotalCycleDays:             totalDays,
		RawRemainingDays:           rawRem,
		RemainingDays:              remDays,
		RemainingRatio:             ratioFloat,
		OriginalCurrency:           origCur,
		PrimaryCurrency:            primCur,
		ExchangeRate:               rateFloat,
		RemainingValueMinor:        remMinor,
		RemainingValuePrimaryMinor: remPrimMinor,
		AskingPricePrimaryMinor:    askingPrim,
		PremiumDeltaPrimaryMinor:   premDelta,
		PremiumPercent:             premPct,
	}
}

// CalculateCostShareSummary summarizes shared seats and owner net cost across currencies.
func CalculateCostShareSummary(
	assetAmountMinor int64,
	assetCurrency, primaryCurrency string,
	quotes []RateQuote,
	shares []model.AssetCostShare,
) model.CostShareSummary {
	aCur := strings.ToUpper(strings.TrimSpace(assetCurrency))
	pCur := strings.ToUpper(strings.TrimSpace(primaryCurrency))
	grossPrimary := ConvertMinor(assetAmountMinor, aCur, pCur, quotes)

	var totalAsset, totalPrimary, paidPrimary, unpaidPrimary int64
	var paidCnt, unpaidCnt int
	breakdown := make([]model.CostShareBreakdownItem, 0, len(shares))

	for _, s := range shares {
		sCur := strings.ToUpper(strings.TrimSpace(s.Currency))
		inAsset := ConvertMinor(s.ShareAmountMinor, sCur, aCur, quotes)
		inPrim := ConvertMinor(s.ShareAmountMinor, sCur, pCur, quotes)
		totalAsset += inAsset
		totalPrimary += inPrim
		if s.PaidStatus == "paid" {
			paidPrimary += inPrim
			paidCnt++
		} else {
			unpaidPrimary += inPrim
			unpaidCnt++
		}
		breakdown = append(breakdown, model.CostShareBreakdownItem{
			ID:                      s.ID,
			MemberName:              s.MemberName,
			OriginalCurrency:        sCur,
			ShareAmountMinor:        s.ShareAmountMinor,
			ShareAmountAssetMinor:   inAsset,
			ShareAmountPrimaryMinor: inPrim,
			PaidStatus:              s.PaidStatus,
		})
	}

	netAsset := assetAmountMinor - totalAsset
	netPrimary := grossPrimary - totalPrimary
	netAfterPaid := grossPrimary - paidPrimary

	return model.CostShareSummary{
		AssetCurrency:               aCur,
		PrimaryCurrency:             pCur,
		GrossAssetMinor:             assetAmountMinor,
		GrossPrimaryMinor:           grossPrimary,
		TotalSharedAssetMinor:       totalAsset,
		TotalSharedPrimaryMinor:     totalPrimary,
		PaidSharedPrimaryMinor:      paidPrimary,
		UnpaidSharedPrimaryMinor:    unpaidPrimary,
		NetOwnerAssetMinor:          netAsset,
		NetOwnerPrimaryMinor:        netPrimary,
		NetOwnerAfterPaidPrimaryMin: netAfterPaid,
		ShareCount:                  len(shares),
		PaidShareCount:              paidCnt,
		UnpaidShareCount:            unpaidCnt,
		IsOverRecovered:             netPrimary < 0,
		Breakdown:                   breakdown,
	}
}

// MaskIPAddress masks the middle octets/hextets of an IPv4 or IPv6 address for safe public sharing.
func MaskIPAddress(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		if addr.Is4() {
			parts := strings.Split(addr.String(), ".")
			if len(parts) == 4 {
				return fmt.Sprintf("%s.*.*.%s", parts[0], parts[3])
			}
		}
		if addr.Is6() {
			parts := strings.Split(addr.StringExpanded(), ":")
			if len(parts) == 8 {
				return fmt.Sprintf("%s:%s:****:****:%s", parts[0], parts[1], parts[7])
			}
		}
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return trimmed[:2] + "****" + trimmed[len(trimmed)-2:]
}
