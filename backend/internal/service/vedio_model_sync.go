package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// syncVedioModels uses the authenticated price tree as the account's live model catalog.
func (s *AccountTestService) syncVedioModels(ctx context.Context, a *Account) (*UpstreamModelCatalog, error) {
	base, err := s.validateUpstreamBaseURL(a.GetCredential("base_url"))
	if err != nil {
		return nil, err
	}
	result := &UpstreamModelCatalog{Models: []string{}, DiscoverySource: "media_catalog"}
	seen := map[string]bool{}
	for page := 1; page <= 100; page++ {
		body, _ := json.Marshal(map[string]int{"status": 1, "page": page, "pageSize": 50})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/account/opc/user/model-price/trees", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+a.GetCredential("api_key"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.httpUpstream.Do(req, s.grokTestProxyURL(a), a.ID, a.Concurrency)
		if err != nil {
			return nil, newUpstreamModelSyncInternalError("Media catalog connection failed", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		var response struct {
			Code json.RawMessage `json:"code"`
			Data struct {
				Pages   int `json:"pages"`
				Records []struct {
					Models []struct {
						Key string `json:"modelKey"`
					} `json:"models"`
				} `json:"records"`
			} `json:"data"`
		}
		if resp.StatusCode != 200 || json.Unmarshal(data, &response) != nil || strings.Trim(string(response.Code), "\"") != "0" {
			return nil, fmt.Errorf("media catalog authentication or response failed")
		}
		for _, group := range response.Data.Records {
			for _, model := range group.Models {
				for _, public := range vedioModels {
					if public.Upstream == model.Key && !seen[public.ID] {
						seen[public.ID] = true
						result.Models = append(result.Models, public.ID)
					}
				}
			}
		}
		if page >= response.Data.Pages {
			return result, nil
		}
	}
	return nil, fmt.Errorf("media catalog exceeded page limit")
}
