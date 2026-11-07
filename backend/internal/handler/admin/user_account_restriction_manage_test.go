package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type restrictionManageStub struct {
	service.UserAccountRestrictionRepository
	filter       service.UserAccountRestrictionFilter
	removeKeys   []service.UserAccountRestrictionKey
	addUsers     []int64
	addGroup     int64
	addAccounts  []int64
	removeUsers  []int64
	addAffected  []int64
	err          error
	before       service.UserAccountRestrictions
	active       service.UserAccountRestrictions
	replaceCalls int
}

func (s *restrictionManageStub) GetByUserID(context.Context, int64) (service.UserAccountRestrictions, error) {
	return s.before, s.err
}

func (s *restrictionManageStub) GetActiveByUserID(context.Context, int64) (service.UserAccountRestrictions, error) {
	return s.active, s.err
}

func (s *restrictionManageStub) Replace(context.Context, int64, int64, []int64) error {
	s.replaceCalls++
	return s.err
}

func (s *restrictionManageStub) List(_ context.Context, f service.UserAccountRestrictionFilter) ([]service.UserAccountRestrictionEntry, int64, error) {
	s.filter = f
	if s.err != nil {
		return nil, 0, s.err
	}
	return nil, 0, nil
}

func (s *restrictionManageStub) Remove(_ context.Context, keys []service.UserAccountRestrictionKey) ([]int64, int64, error) {
	s.removeKeys = keys
	if s.err != nil {
		return nil, 0, s.err
	}
	return s.removeUsers, int64(len(keys)), nil
}

func (s *restrictionManageStub) AddBatch(_ context.Context, users []int64, group int64, accounts []int64) ([]int64, error) {
	s.addUsers, s.addGroup, s.addAccounts = users, group, accounts
	if s.err != nil {
		return nil, s.err
	}
	return s.addAffected, nil
}

func newRestrictionManageRouter(repo *restrictionManageStub, invalidator *restrictionInvalidatorStub) (*gin.Engine, func(method, path, body string) *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	h := &UserHandler{adminService: restrictionAdminStub{}}
	h.ConfigureAccountRestrictions(repo, invalidator)
	router := gin.New()
	router.GET("/users/account-restrictions", h.ListAccountRestrictionOverview)
	router.POST("/users/account-restrictions/remove", h.RemoveAccountRestrictions)
	router.POST("/users/account-restrictions/batch", h.BatchAddAccountRestrictions)
	router.GET("/users/:id/account-restrictions", h.GetAccountRestrictions)
	router.PUT("/users/:id/groups/:group_id/account-restrictions", h.UpdateAccountRestrictions)
	return router, func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w
	}
}

func TestAccountRestrictionOverviewParsesFilters(t *testing.T) {
	repo := &restrictionManageStub{}
	_, call := newRestrictionManageRouter(repo, &restrictionInvalidatorStub{})

	w := call("GET", "/users/account-restrictions?user_id=7&group_id=3&account_id=99&search=abc&stale_only=true&page=2&page_size=500", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, int64(7), repo.filter.UserID)
	require.Equal(t, int64(3), repo.filter.GroupID)
	require.Equal(t, int64(99), repo.filter.AccountID)
	require.Equal(t, "abc", repo.filter.Search)
	require.True(t, repo.filter.StaleOnly)
	require.Equal(t, 2, repo.filter.Page)
	require.Equal(t, service.UserAccountRestrictionListMaxPageSize, repo.filter.PageSize, "page size must be capped")
	require.Contains(t, w.Body.String(), `"items":[]`, "empty result must serialize as an array")

	require.Equal(t, http.StatusBadRequest, call("GET", "/users/account-restrictions?user_id=abc", "").Code)
	require.Equal(t, http.StatusBadRequest, call("GET", "/users/account-restrictions?account_id=-1", "").Code)
}

func TestRemoveAccountRestrictionsInvalidatesAffectedUsers(t *testing.T) {
	repo := &restrictionManageStub{removeUsers: []int64{7, 8}}
	invalidator := &restrictionInvalidatorStub{}
	_, call := newRestrictionManageRouter(repo, invalidator)

	w := call("POST", "/users/account-restrictions/remove", `{"keys":[{"user_id":7,"group_id":1,"account_id":11},{"user_id":8,"group_id":1,"account_id":12}]}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Len(t, repo.removeKeys, 2)
	require.Equal(t, []int64{7, 8}, invalidator.users)

	for _, body := range []string{`{}`, `{"keys":[]}`, `not json`} {
		require.Equal(t, http.StatusBadRequest, call("POST", "/users/account-restrictions/remove", body).Code, body)
	}
	require.Len(t, invalidator.users, 2, "rejected requests must not invalidate")

	repo.err = service.ErrInvalidAccountRestriction
	require.Equal(t, http.StatusBadRequest, call("POST", "/users/account-restrictions/remove", `{"keys":[{"user_id":0,"group_id":1,"account_id":11}]}`).Code)
	require.Len(t, invalidator.users, 2, "failed removal must not invalidate")
}

func TestBatchAddAccountRestrictions(t *testing.T) {
	repo := &restrictionManageStub{addAffected: []int64{7, 8}}
	invalidator := &restrictionInvalidatorStub{}
	_, call := newRestrictionManageRouter(repo, invalidator)

	w := call("POST", "/users/account-restrictions/batch", `{"user_ids":[7,8],"group_id":2,"account_ids":[21,22]}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, []int64{7, 8}, repo.addUsers)
	require.Equal(t, int64(2), repo.addGroup)
	require.Equal(t, []int64{21, 22}, repo.addAccounts)
	require.Equal(t, []int64{7, 8}, invalidator.users)

	tooManyUsers := make([]string, service.UserAccountRestrictionBatchMaxUsers+1)
	for i := range tooManyUsers {
		tooManyUsers[i] = "1"
	}
	for _, body := range []string{
		`{"user_ids":[],"group_id":2,"account_ids":[21]}`,
		`{"user_ids":[7],"group_id":0,"account_ids":[21]}`,
		`{"user_ids":[7],"group_id":2,"account_ids":[]}`,
		`{"user_ids":[` + strings.Join(tooManyUsers, ",") + `],"group_id":2,"account_ids":[21]}`,
	} {
		require.Equal(t, http.StatusBadRequest, call("POST", "/users/account-restrictions/batch", body).Code, body)
	}
	require.Len(t, invalidator.users, 2)

	repo.err = service.ErrUserNotFound
	require.Equal(t, http.StatusNotFound, call("POST", "/users/account-restrictions/batch", `{"user_ids":[7],"group_id":2,"account_ids":[21]}`).Code)
	require.Len(t, invalidator.users, 2, "failed batch must not invalidate")
}

func TestGetAccountRestrictionsReturnsOnlyActiveRules(t *testing.T) {
	repo := &restrictionManageStub{
		before: service.UserAccountRestrictions{1: {11, 99}},
		active: service.UserAccountRestrictions{1: {11}},
	}
	_, call := newRestrictionManageRouter(repo, &restrictionInvalidatorStub{})

	w := call("GET", "/users/7/account-restrictions", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"1":[11]`)
	require.NotContains(t, w.Body.String(), "99", "stale account IDs must not reach the dialog")
}

func TestUpdateAccountRestrictionsReplacesStaleRules(t *testing.T) {
	repo := &restrictionManageStub{before: service.UserAccountRestrictions{1: {11, 99}}}
	invalidator := &restrictionInvalidatorStub{}
	_, call := newRestrictionManageRouter(repo, invalidator)

	require.Equal(t, http.StatusOK, call("PUT", "/users/7/groups/1/account-restrictions", `{"account_ids":[11]}`).Code)
	require.Equal(t, 1, repo.replaceCalls)
	require.Equal(t, []int64{7}, invalidator.users)
}

func TestFormatRestrictionIDsIsSortedAndStable(t *testing.T) {
	in := []int64{30, 4, 12}
	require.Equal(t, "4,12,30", formatRestrictionIDs(in))
	require.Equal(t, []int64{30, 4, 12}, in, "input must not be reordered")
	require.Equal(t, "", formatRestrictionIDs(nil))
}
