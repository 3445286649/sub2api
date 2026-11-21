package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// VedioPrice is a public selling tariff. Provider IDs and costs never belong here.
type VedioPrice struct {
	Resolution     string  `json:"resolution,omitempty"`
	Duration       int     `json:"duration,omitempty"`
	ReferenceVideo *bool   `json:"reference_video,omitempty"`
	Version        string  `json:"version,omitempty"`
	Unit           string  `json:"unit"` // request, second, item, token
	Price          float64 `json:"price"`
	OutputPrice    float64 `json:"output_price,omitempty"` // per million tokens
	// Optional display-only references, in the same units as the selling prices.
	// Discounts are derived from selling/reference prices, never applied again in billing.
	OfficialPrice       *float64 `json:"official_price,omitempty"`
	OfficialOutputPrice *float64 `json:"official_output_price,omitempty"`
	MaxCost             float64  `json:"max_cost,omitempty"`           // fixed token escrow, exclusive with reserve_per_second
	ReservePerSecond    float64  `json:"reserve_per_second,omitempty"` // alternative duration-based token escrow
}

type VedioQuote struct {
	Tariff     VedioPrice `json:"tariff"`
	Multiplier float64    `json:"multiplier"`
	Quantity   float64    `json:"quantity"`
	Amount     float64    `json:"amount"`
	Hash       string     `json:"quote_hash,omitempty"`
}

// A confirmation fingerprint, not an authorization credential. The server always
// computes the authoritative tariff again. Bind the entire request and identity.
func VedioQuoteHash(key *APIKey, body []byte, q VedioQuote) string {
	q.Hash = ""
	group := int64(0)
	if key.Group != nil {
		group = key.Group.ID
	}
	data, _ := json.Marshal(struct {
		User, Key, Group int64
		Request          string
		Quote            VedioQuote
	}{key.UserID, key.ID, group, HashUsageRequestPayload(body), q})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func ValidateVedioPrices(prices []VedioPrice) error {
	if len(prices) > 100 {
		return fmt.Errorf("too many media price tiers")
	}
	seen := map[string]bool{}
	for _, p := range prices {
		for _, reference := range []*float64{p.OfficialPrice, p.OfficialOutputPrice} {
			if reference != nil && (*reference <= 0 || math.IsNaN(*reference) || math.IsInf(*reference, 0)) {
				return infraerrors.BadRequest("INVALID_MEDIA_REFERENCE_PRICE", "official media reference prices must be finite and positive")
			}
		}
		if p.Unit != "token" && p.OfficialOutputPrice != nil {
			return infraerrors.BadRequest("INVALID_MEDIA_REFERENCE_PRICE", "official output reference price requires token billing")
		}
		for _, n := range []float64{p.Price, p.OutputPrice, p.MaxCost, p.ReservePerSecond} {
			if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				return fmt.Errorf("media prices must be finite and non-negative")
			}
		}
		if p.Duration < 0 || p.Duration > 600 {
			return fmt.Errorf("invalid media duration tier")
		}
		switch p.Unit {
		case "request", "second", "item":
			if p.ReservePerSecond != 0 {
				return fmt.Errorf("per-second reservation requires token billing")
			}
		case "token":
			if (p.MaxCost > 0) == (p.ReservePerSecond > 0) {
				return fmt.Errorf("token media prices require exactly one reservation mode")
			}
		default:
			return fmt.Errorf("invalid media billing unit")
		}
		ref := "*"
		if p.ReferenceVideo != nil {
			ref = fmt.Sprint(*p.ReferenceVideo)
		}
		key := fmt.Sprintf("%s/%d/%s/%s", p.Resolution, p.Duration, ref, p.Version)
		if seen[key] {
			return fmt.Errorf("duplicate media price tier")
		}
		seen[key] = true
	}
	return nil
}

func QuoteVedio(prices []VedioPrice, resolution string, duration, outputs int, referenceVideo bool, version string, multiplier float64) (VedioQuote, error) {
	var quote VedioQuote
	if err := ValidateVedioPrices(prices); err != nil {
		return quote, err
	}
	if multiplier < 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) || outputs < 1 {
		return quote, fmt.Errorf("invalid media quote")
	}
	best := -1
	ambiguous := false
	for _, p := range prices {
		if p.Resolution != "" && p.Resolution != resolution || p.Duration != 0 && p.Duration != duration || p.Version != "" && p.Version != version || p.ReferenceVideo != nil && *p.ReferenceVideo != referenceVideo {
			continue
		}
		score := 0
		if p.Resolution != "" {
			score++
		}
		if p.Duration != 0 {
			score++
		}
		if p.Version != "" {
			score++
		}
		if p.ReferenceVideo != nil {
			score++
		}
		if score == best {
			ambiguous = true
		}
		if score > best {
			best = score
			ambiguous = false
			quote.Tariff = p
		}
	}
	if best < 0 || ambiguous {
		return quote, fmt.Errorf("media specification has no unique price")
	}
	quote.Multiplier = multiplier
	quote.Quantity = 1
	switch quote.Tariff.Unit {
	case "second":
		if duration <= 0 {
			return quote, fmt.Errorf("duration is required for per-second billing")
		}
		quote.Quantity = float64(duration)
	case "item":
		quote.Quantity = float64(outputs)
	}
	quote.Amount = QuantizeUsageBillingAmount(quote.Tariff.Price * quote.Quantity * multiplier)
	if quote.Tariff.Unit == "token" {
		reserve := quote.Tariff.MaxCost
		if quote.Tariff.ReservePerSecond > 0 {
			if duration <= 0 || duration > 600 {
				return VedioQuote{}, fmt.Errorf("duration is required for per-second token reservation")
			}
			reserve = quote.Tariff.ReservePerSecond * float64(duration)
		}
		quote.Amount = QuantizeUsageBillingAmount(reserve * multiplier)
	}
	if math.IsInf(quote.Amount, 0) || math.IsNaN(quote.Amount) {
		return VedioQuote{}, fmt.Errorf("media quote overflow")
	}
	return quote, nil
}

func (q VedioQuote) Settle(successful, total, inputTokens, outputTokens int) (float64, error) {
	amount, err := q.settlementCost(successful, total, inputTokens, outputTokens)
	if err != nil {
		return 0, err
	}
	if amount > q.Amount {
		return 0, fmt.Errorf("media settlement exceeds reserved quote")
	}
	return amount, nil
}

// Account statistics use the same delivered units without an escrow ceiling.
func (q VedioQuote) settlementCost(successful, total, inputTokens, outputTokens int) (float64, error) {
	if total <= 0 || successful < 0 || successful > total || inputTokens < 0 || outputTokens < 0 {
		return 0, fmt.Errorf("invalid media settlement units")
	}
	amount := q.Amount * float64(successful) / float64(total)
	if q.Tariff.Unit == "token" {
		amount = (float64(inputTokens)*q.Tariff.Price + float64(outputTokens)*q.Tariff.OutputPrice) / 1e6 * q.Multiplier
	}
	amount = QuantizeUsageBillingAmount(amount)
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		return 0, fmt.Errorf("invalid media settlement amount")
	}
	return amount, nil
}
