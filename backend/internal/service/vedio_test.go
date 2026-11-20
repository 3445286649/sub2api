package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
)

func TestVedioPricingSpecificationsAndSettlement(t *testing.T) {
	ref := true
	prices := []VedioPrice{{Unit: "request", Price: 1}, {Resolution: "1080p", Unit: "second", Price: .1}, {Resolution: "1080p", ReferenceVideo: &ref, Unit: "second", Price: .2}}
	q, err := QuoteVedio(prices, "1080p", 10, 1, true, "", 1.5)
	if err != nil || q.Amount != 3 {
		t.Fatalf("quote=%+v err=%v", q, err)
	}
	got, err := q.Settle(1, 1, 0, 0)
	if err != nil || got != 3 {
		t.Fatalf("settlement %v %v", got, err)
	}
	music, err := QuoteVedio([]VedioPrice{{Unit: "item", Price: .25}}, "", 0, 2, false, "chirp-hawk", 1)
	if err != nil || music.Amount != .5 {
		t.Fatal(music, err)
	}
	got, err = music.Settle(1, 2, 0, 0)
	if err != nil || got != .25 {
		t.Fatal(got, err)
	}
	if _, err = QuoteVedio([]VedioPrice{{Resolution: "1080p", Unit: "request", Price: 1}}, "720p", 5, 1, false, "", 1); err == nil {
		t.Fatal("unpriced specification accepted")
	}
	if err = ValidateVedioPrices([]VedioPrice{{Unit: "request", Price: math.NaN()}}); err == nil {
		t.Fatal("NaN accepted")
	}
	if _, err = QuoteVedio([]VedioPrice{{Resolution: "1080p", Unit: "request", Price: 1}, {Duration: 5, Unit: "request", Price: 2}}, "1080p", 5, 1, false, "", 1); err == nil {
		t.Fatal("ambiguous price accepted")
	}
	q, err = QuoteVedio([]VedioPrice{{Unit: "token", Price: 1, OutputPrice: 2, MaxCost: 5}}, "", 5, 1, false, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Settle(1, 1, 1_000_000, 3_000_000); err == nil {
		t.Fatal("unbounded token settlement accepted")
	}
}

func TestVedioPricesCannotReplaceOtherPlatformPrices(t *testing.T) {
	p := ChannelModelPricing{Platform: PlatformOpenAI, Models: []string{"example-model"}, BillingMode: BillingModePerRequest, MediaPrices: []VedioPrice{{Unit: "second", Price: .2}}}
	if err := validatePricingEntries([]ChannelModelPricing{p}); err == nil {
		t.Fatal("media tiers must not bypass another platform's required price")
	}
	p.Platform = PlatformVedio
	if err := validatePricingEntries([]ChannelModelPricing{p}); err != nil {
		t.Fatal(err)
	}
}

func TestVedioDocumentedParameters(t *testing.T) {
	tests := []struct {
		body  string
		valid bool
	}{
		{`{"model":"video-720p","prompt":"test","duration":5}`, true},
		{`{"model":"video-720p","prompt":"test","duration":6}`, false},
		{`{"model":"video-720p","prompt":"test","duration":5,"reference_videos":["https://example.com/a.mp4"]}`, false},
		{`{"model":"minimax-h3-1080p","prompt":"test","duration":10,"resolution":"1080p"}`, true},
		{`{"model":"minimax-h3-1080p","prompt":"test","duration":5}`, false},
		{`{"model":"happyhorse-1.1-image","prompt":"test","duration":5,"resolution":"1080P"}`, false},
		{`{"model":"happyhorse-1.1-image","prompt":"test","duration":5,"resolution":"1080P","first_image":"https://example.com/a.png"}`, true},
		{`{"model":"seedance-2.5","prompt":"test","duration":5,"reference_audios":["https://example.com/a.mp3"]}`, false},
		{`{"model":"seedream-5.0","prompt":"test"}`, true},
		{`{"model":"suno-music","mv":"chirp-hawk","gpt_description_prompt":"instrumental"}`, true},
		{`{"model":"suno-music","mv":"chirp-hawk","prompt":"lyrics"}`, false},
		{`{"model":"video-720p","prompt":"test","duration":5,"callback_url":"https://evil.example.com"}`, false},
		{`{"model":"video-720p","prompt":"test","duration":5,"first_image":"http://127.0.0.1/a"}`, false},
		{`{"model":"video-720p","prompt":"test","duration":5,"watermark":"false"}`, false},
	}
	for _, tt := range tests {
		_, _, err := ParseVedioRequest([]byte(tt.body), "")
		if (err == nil) != tt.valid {
			t.Errorf("valid=%v err=%v body=%s", tt.valid, err, tt.body)
		}
	}
	if len(vedioModels) != 29 || len(vedioParameters) != 29 {
		t.Fatal("incomplete media catalog")
	}
}

func TestVedioPublicTaskOmitsProviderInformation(t *testing.T) {
	task := &VedioTask{ID: "vedio_public", Model: "video-standard", Kind: "video", State: "processing", Body: map[string]json.RawMessage{"model": json.RawMessage(`"secret-provider-model"`)}, Items: []VedioItem{{UpstreamID: "secret-id", State: "processing", URL: "https://secret-provider.example.com/result.mp4"}}}
	data, err := json.Marshal(task.Public())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-provider", "secret-id", "AccountID", "Upstream", "Body"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("public task leaked %s", secret)
		}
	}
}

func TestVedioParallelPriceCalculations(t *testing.T) {
	prices := []VedioPrice{{Resolution: "720p", Unit: "second", Price: .1}, {Resolution: "1080p", Unit: "second", Price: .2}}
	var wg sync.WaitGroup
	errors := make(chan error, 64)
	for worker := 0; worker < 64; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 1000; n++ {
				q, err := QuoteVedio(prices, "1080p", 10, 1, false, "", 1.25)
				if err != nil || q.Amount != 2.5 {
					errors <- fmt.Errorf("quote %v error %v", q.Amount, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
}
