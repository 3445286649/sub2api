package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
	"strconv"
	"strings"
	"time"
)

func applyUsagePayer(c *gin.Context, f *usagestats.UsageLogFilters) bool {
	f.Payer = strings.TrimSpace(c.DefaultQuery("payer", "all"))
	if !usagestats.ValidPayer(f.Payer) {
		response.BadRequest(c, "Invalid payer")
		return false
	}
	if raw := c.Query("team_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || f.Payer == "personal" {
			response.BadRequest(c, "Invalid team_id")
			return false
		}
		f.TeamID = &id
		f.Payer = "team"
	}
	return true
}

// Charts is scoped to the usage screen, so financial dashboards retain their
// established defaults. It shares the exact filters used by the detail table.
func (h *UsageHandler) Charts(c *gin.Context) {
	f, ok := parseAdminUsageFilters(c)
	if !ok {
		return
	}
	if f.StartTime == nil || f.EndTime == nil || !f.StartTime.Before(*f.EndTime) || f.EndTime.Sub(*f.StartTime) > 366*24*time.Hour {
		response.BadRequest(c, "A time range of at most 366 days is required")
		return
	}
	ctx := c.Request.Context()
	out := gin.H{}
	switch c.DefaultQuery("part", "charts") {
	case "models":
		source := c.DefaultQuery("model_source", "requested")
		if !usagestats.IsValidModelSource(source) {
			response.BadRequest(c, "Invalid model_source")
			return
		}
		data, err := h.usageService.GetModelStatsWithFiltersBySource(ctx, *f.StartTime, *f.EndTime, f, source)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		out["models"] = data
	case "users":
		f.RankingSort = c.DefaultQuery("sort_by", "total_tokens")
		f.Endpoint = c.Query("endpoint")
		f.EndpointType = c.DefaultQuery("endpoint_type", "inbound")
		f.ModelFilterSource = usagestats.NormalizeModelSource(c.Query("model_source"))
		if adminaccess.RestrictedFromContext(ctx) != nil {
			response.Forbidden(c, "Interactive admin access required")
			return
		}
		data, err := h.usageService.ReportingMembers(ctx, f)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		out["users"] = data
	default:
		data, err := h.usageService.GetUsageTrendWithFilters(ctx, *f.StartTime, *f.EndTime, c.DefaultQuery("granularity", "day"), f)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		out["trend"] = data
		groups, err := h.usageService.GetGroupStatsWithFilters(ctx, *f.StartTime, *f.EndTime, f)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		out["groups"] = groups
	}
	response.Success(c, out)
}
func (h *UsageHandler) Options(c *gin.Context) {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Interactive admin access required")
		return
	}
	f, ok := parseAdminUsageFilters(c)
	if !ok {
		return
	}
	if _, present := c.Request.URL.Query()["search"]; present {
		search := strings.TrimSpace(c.Query("search"))
		if len(search) > 200 {
			response.BadRequest(c, "Search too long")
			return
		}
		f.OptionsSearch = &search
	}
	out, err := h.usageService.ReportingOptions(c.Request.Context(), f)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, out)
}
