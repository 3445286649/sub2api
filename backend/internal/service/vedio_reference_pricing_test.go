package service

import (
	"encoding/json"
	"math"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestVedioOfficialReferencePricesDoNotChangeBilling(t *testing.T) {
	var prices []VedioPrice
	require.NoError(t, json.Unmarshal([]byte(`[{"unit":"token","price":56,"output_price":56,"official_price":70,"official_output_price":70,"max_cost":10}]`), &prices))
	require.NoError(t, ValidateVedioPrices(prices))
	encoded, err := json.Marshal(prices)
	require.NoError(t, err)
	require.JSONEq(t, `[{"unit":"token","price":56,"output_price":56,"official_price":70,"official_output_price":70,"max_cost":10}]`, string(encoded))
	q, err := QuoteVedio(prices, "720p", 5, 1, false, "", .5)
	require.NoError(t, err)
	amount, err := q.Settle(1, 1, 50_000, 50_000)
	require.NoError(t, err)
	require.Equal(t, 2.8, amount, "selling price and group multiplier apply once; reference prices never affect charges")
}

func TestVedioOfficialReferencePriceValidation(t *testing.T) {
	for _, field := range []string{"official_price", "official_output_price"} {
		for _, n := range []string{"-1", "0"} {
			var prices []VedioPrice
			require.NoError(t, json.Unmarshal([]byte(`[{"unit":"token","price":0,"max_cost":1,"`+field+`":`+n+`}]`), &prices))
			err := ValidateVedioPrices(prices)
			require.Error(t, err, field+"="+n)
			require.True(t, infraerrors.IsBadRequest(err), "invalid admin reference prices must be a 400 error")
		}
	}
	require.Error(t, ValidateVedioPrices([]VedioPrice{{Unit: "request", Price: 1, OfficialOutputPrice: float64Ptr(2)}}))
	require.Error(t, ValidateVedioPrices([]VedioPrice{{Unit: "request", Price: 1, OfficialPrice: float64Ptr(math.Inf(1))}}))
	require.Error(t, ValidateVedioPrices([]VedioPrice{{Unit: "token", Price: 1, MaxCost: 1, OfficialOutputPrice: float64Ptr(math.NaN())}}))
	// A free selling price is valid, and existing configurations need no reference prices.
	require.NoError(t, ValidateVedioPrices([]VedioPrice{{Unit: "second", Price: 0, OfficialPrice: float64Ptr(2)}}))
	require.NoError(t, ValidateVedioPrices([]VedioPrice{{Unit: "request", Price: 1}}))
}
