package domain

// DeepSeekToolPricing configures tool-specific base prices in USD.
// Search/Fetch entries fall back to the legacy shared price when absent.
// ASR, TTS and OCR use explicitly configured unit prices.
type DeepSeekToolPricing struct {
	Mode                  string   `json:"mode"`
	PricePerCall          *float64 `json:"price_per_call,omitempty"`
	PricePerHour          *float64 `json:"price_per_hour,omitempty"`
	PricePerMillionChars  *float64 `json:"price_per_million_chars,omitempty"`
	PricePerThousandPages *float64 `json:"price_per_thousand_pages,omitempty"`
	RateMultiplier        *float64 `json:"rate_multiplier,omitempty"`
}
