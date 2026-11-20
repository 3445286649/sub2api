package service

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVedioTokenReserveFollowsRequestedDuration(t *testing.T) {
	var prices []VedioPrice
	require.NoError(t, json.Unmarshal([]byte(`[{"unit":"token","price":56,"output_price":56,"reserve_per_second":1.5}]`), &prices))
	q, err := QuoteVedio(prices, "720p", 5, 1, false, "", 2)
	require.NoError(t, err)
	require.Equal(t, 15.0, q.Amount)
	actual, err := q.Settle(1, 1, 0, 100000)
	require.NoError(t, err)
	require.Equal(t, 11.2, actual)
	_, err = QuoteVedio(prices, "720p", 0, 1, false, "", 1)
	require.Error(t, err)
	q, err = QuoteVedio(prices, "720p", 10, 1, false, "", 1)
	require.NoError(t, err)
	require.Equal(t, 15.0, q.Amount)
}

func TestVedioTokenReservationRejectsInvalidPrices(t *testing.T) {
	for _, price := range []VedioPrice{
		{Unit: "token", Price: 56},
		{Unit: "token", Price: 56, MaxCost: 10, ReservePerSecond: 1.5},
		{Unit: "token", Price: 56, ReservePerSecond: -1},
		{Unit: "token", Price: 56, ReservePerSecond: math.Inf(1)},
		{Unit: "token", Price: 56, ReservePerSecond: math.NaN()},
		{Unit: "request", Price: 1, ReservePerSecond: 1.5},
	} {
		require.Error(t, ValidateVedioPrices([]VedioPrice{price}))
	}
}

func TestVedioTokenTotalUsageRequiresEqualPrices(t *testing.T) {
	for _, tt := range []struct {
		name, usage string
		outputPrice float64
		completed   bool
	}{
		{"documented total", `{"total_tokens":100000}`, 56, true},
		{"different prices", `{"total_tokens":100000}`, 57, false},
		{"negative total", `{"total_tokens":-1}`, 56, false},
		{"missing total", `{}`, 56, false},
		{"invalid explicit usage", `{"input_tokens":-1,"output_tokens":0,"total_tokens":100000}`, 56, false},
		{"partial usage", `{"input_tokens":10,"total_tokens":100000}`, 56, false},
		{"null explicit usage", `{"input_tokens":null,"output_tokens":null,"total_tokens":100000}`, 56, false},
		{"over reserved", `{"total_tokens":1000000}`, 56, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, task, up, b, store, media := vedioPipeline(t, "video")
			q, err := QuoteVedio([]VedioPrice{{Unit: "token", Price: 56, OutputPrice: tt.outputPrice, MaxCost: 10}}, "720p", 5, 1, false, "", 1)
			require.NoError(t, err)
			task.Quote = q
			up.call = func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					return vedioJSON(202, `{"id":"token-video"}`), nil
				}
				return vedioJSON(200, `{"status":"completed","video_url":"https://provider.example/video.mp4","usage":`+tt.usage+`}`), nil
			}
			s.process(context.Background(), task)
			s.process(context.Background(), store.saved)
			if tt.completed {
				require.Equal(t, "completed", store.saved.State)
				require.Equal(t, 5.6, b.cost)
				require.Equal(t, 1, media.saves)
			} else {
				require.Equal(t, "manual_required", store.saved.State)
				require.Equal(t, "billing_needs_review", store.saved.ErrorCode)
				require.Zero(t, media.saves)
				require.Zero(t, b.captures)
			}
		})
	}
}
