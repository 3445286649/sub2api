package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// syncVedioModels uses the authenticated price tree as the account's live model catalog.
func (s *AccountTestService) syncVedioModels(ctx context.Context, a *Account) (*UpstreamModelCatalog, error) {
	if a == nil || a.Type != AccountTypeAPIKey || strings.TrimSpace(a.GetCredential("api_key")) == "" {
		return nil, newUpstreamModelSyncConfigError("请填写媒体账号的 API Key", nil)
	}
	base, err := vedioServiceBaseURL(a.GetCredential("base_url"))
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("媒体服务地址无效，请检查 Base URL", err)
	}
	base, err = s.validateUpstreamBaseURL(base)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("媒体服务地址未通过连接策略校验，请检查 Base URL 和站点允许列表", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	result := &UpstreamModelCatalog{Models: []string{}, DiscoverySource: "media_catalog"}
	seen := map[string]bool{}
	for page := 1; page <= 100; page++ {
		body, _ := json.Marshal(map[string]int{"status": 1, "page": page, "pageSize": 50})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/account/opc/user/model-price/trees", bytes.NewReader(body))
		if err != nil {
			return nil, newUpstreamModelSyncConfigError("媒体服务地址无效，请检查 Base URL", err)
		}
		req.Header.Set("Authorization", "Bearer "+a.GetCredential("api_key"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.httpUpstream.Do(req, s.grokTestProxyURL(a), a.ID, a.Concurrency)
		if err != nil {
			return nil, newUpstreamModelSyncUpstreamError("媒体模型目录连接失败，请稍后重试或检查代理配置", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, newUpstreamModelSyncUpstreamError("媒体模型目录读取失败，请稍后重试", readErr)
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, newUpstreamModelSyncConfigError("媒体账号认证失败，请检查 API Key 和账号权限", nil)
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return nil, newUpstreamModelSyncConfigError("媒体模型目录接口不存在，请检查 Base URL 的服务路径", nil)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, newUpstreamModelSyncUpstreamError(fmt.Sprintf("媒体模型目录暂不可用（HTTP %d），请稍后重试", resp.StatusCode), nil)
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
		if json.Unmarshal(data, &response) != nil || strings.Trim(string(response.Code), "\"") != "0" {
			return nil, newUpstreamModelSyncUpstreamError("媒体模型目录响应无效，请检查账号权限和服务配置", nil)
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
			if len(result.Models) == 0 {
				return nil, newUpstreamModelSyncUpstreamError("此媒体账号暂无可接入的模型，请检查模型权限", nil)
			}
			return result, nil
		}
	}
	return nil, newUpstreamModelSyncUpstreamError("媒体模型目录超过分页限制，请稍后重试", nil)
}
