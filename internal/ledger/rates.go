package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/uptrace/bun"
)

// Baseline USD -> Currency fallback rates so cold-start / air-gapped containers always calculate accurately.
var baselineUSDRates = map[string]float64{
	"CNY": 7.24,
	"EUR": 0.94,
	"GBP": 0.79,
	"JPY": 152.50,
	"HKD": 7.78,
	"TWD": 32.45,
	"SGD": 1.34,
	"CAD": 1.40,
	"AUD": 1.54,
	"KRW": 1410.0,
	"CHF": 0.88,
	"MYR": 4.45,
	"THB": 34.20,
	"INR": 84.50,
	"TRY": 34.80,
	"BRL": 5.95,
}

type RateService struct {
	db    *bun.DB
	guard *netguard.Guard
	url   string
}

func NewRateService(bundb *bun.DB, guard *netguard.Guard, sourceURL string) *RateService {
	if sourceURL == "" {
		sourceURL = "https://open.er-api.com/v6/latest/USD"
	}
	return &RateService{db: bundb, guard: guard, url: sourceURL}
}

func (s *RateService) EnsureBaselineRates(ctx context.Context) error {
	cnt, err := s.db.NewSelect().Model((*model.ExchangeRate)(nil)).Where("user_id IS NULL").Count(ctx)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rows := make([]model.ExchangeRate, 0, len(baselineUSDRates))
	for quote, rate := range baselineUSDRates {
		rows = append(rows, model.ExchangeRate{
			ID:               db.GenerateID("fx"),
			UserID:           nil,
			BaseCurrency:     "USD",
			QuoteCurrency:    quote,
			Rate:             rate,
			IsManualOverride: false,
			FetchedAt:        now,
		})
	}
	_, err = s.db.NewInsert().Model(&rows).Exec(ctx)
	return err
}

func (s *RateService) ListForUser(ctx context.Context, userID string) ([]model.ExchangeRate, []model.ExchangeRate, *string, error) {
	var all []model.ExchangeRate
	err := s.db.NewSelect().
		Model(&all).
		Where("user_id IS NULL OR user_id = ?", userID).
		Order("quote_currency ASC").
		Scan(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	globalRates := make([]model.ExchangeRate, 0, len(all))
	overrides := make([]model.ExchangeRate, 0)
	var lastSynced *string
	for _, r := range all {
		if r.UserID != nil {
			overrides = append(overrides, r)
		} else {
			globalRates = append(globalRates, r)
			if lastSynced == nil || r.FetchedAt > *lastSynced {
				ts := r.FetchedAt
				lastSynced = &ts
			}
		}
	}
	return globalRates, overrides, lastSynced, nil
}

func (s *RateService) QuotesForUser(ctx context.Context, userID string) []RateQuote {
	globals, overrides, _, err := s.ListForUser(ctx, userID)
	if err != nil {
		quotes := make([]RateQuote, 0, len(baselineUSDRates))
		for q, r := range baselineUSDRates {
			quotes = append(quotes, RateQuote{BaseCurrency: "USD", QuoteCurrency: q, Rate: r})
		}
		return quotes
	}
	quotes := make([]RateQuote, 0, len(globals)+len(overrides))
	for _, o := range overrides {
		quotes = append(quotes, RateQuote{
			BaseCurrency:     o.BaseCurrency,
			QuoteCurrency:    o.QuoteCurrency,
			Rate:             o.Rate,
			IsManualOverride: true,
		})
	}
	for _, g := range globals {
		quotes = append(quotes, RateQuote{
			BaseCurrency:     g.BaseCurrency,
			QuoteCurrency:    g.QuoteCurrency,
			Rate:             g.Rate,
			IsManualOverride: false,
		})
	}
	return quotes
}

func (s *RateService) SyncGlobalRates(ctx context.Context) (int, error) {
	client := s.guard.HTTPClient(8 * time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("fetch exchange rates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("exchange rate API returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		BaseCode string             `json:"base_code"`
		Base     string             `json:"base"`
		Rates    map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, fmt.Errorf("decode exchange rates: %w", err)
	}
	base := strings.ToUpper(strings.TrimSpace(payload.BaseCode))
	if base == "" {
		base = strings.ToUpper(strings.TrimSpace(payload.Base))
	}
	if base == "" {
		base = "USD"
	}
	if len(payload.Rates) == 0 {
		return 0, fmt.Errorf("exchange rate payload empty")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	updated := 0
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for quote, rate := range payload.Rates {
			q := strings.ToUpper(strings.TrimSpace(quote))
			if len(q) != 3 || q == base || rate <= 0 {
				continue
			}
			_, delErr := tx.NewDelete().
				Model((*model.ExchangeRate)(nil)).
				Where("user_id IS NULL AND base_currency = ? AND quote_currency = ?", base, q).
				Exec(ctx)
			if delErr != nil {
				return delErr
			}
			row := model.ExchangeRate{
				ID:               db.GenerateID("fx"),
				UserID:           nil,
				BaseCurrency:     base,
				QuoteCurrency:    q,
				Rate:             rate,
				IsManualOverride: false,
				FetchedAt:        now,
			}
			if _, insErr := tx.NewInsert().Model(&row).Exec(ctx); insErr != nil {
				return insErr
			}
			updated++
		}
		return nil
	})
	return updated, err
}

func (s *RateService) UpsertOverride(ctx context.Context, userID, base, quote string, rate float64) (model.ExchangeRate, error) {
	b := strings.ToUpper(strings.TrimSpace(base))
	q := strings.ToUpper(strings.TrimSpace(quote))
	if len(b) != 3 || len(q) != 3 || b == q || rate <= 0 {
		return model.ExchangeRate{}, NewError(http.StatusBadRequest, "INVALID_RATE", "请输入有效的不同币种与大于 0 的汇率")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var existing model.ExchangeRate
	err := s.db.NewSelect().
		Model(&existing).
		Where("user_id = ? AND base_currency = ? AND quote_currency = ?", userID, b, q).
		Scan(ctx)
	if err == nil {
		existing.Rate = rate
		existing.IsManualOverride = true
		existing.FetchedAt = now
		_, uErr := s.db.NewUpdate().Model(&existing).WherePK().Exec(ctx)
		return existing, uErr
	}
	uid := userID
	row := model.ExchangeRate{
		ID:               db.GenerateID("fxo"),
		UserID:           &uid,
		BaseCurrency:     b,
		QuoteCurrency:    q,
		Rate:             rate,
		IsManualOverride: true,
		FetchedAt:        now,
	}
	_, err = s.db.NewInsert().Model(&row).Exec(ctx)
	return row, err
}

func (s *RateService) DeleteOverride(ctx context.Context, userID, id string) error {
	res, err := s.db.NewDelete().
		Model((*model.ExchangeRate)(nil)).
		Where("id = ? AND user_id = ?", id, userID).
		Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NewError(http.StatusNotFound, "OVERRIDE_NOT_FOUND", "未找到该自定义汇率记录")
	}
	return nil
}
