package service

import "time"

const (
	UserAccountRestrictionListMaxPageSize  = 200
	UserAccountRestrictionRemoveMaxKeys    = 500
	UserAccountRestrictionBatchMaxUsers    = 200
	UserAccountRestrictionBatchMaxAccounts = 200
)

// UserAccountRestrictionEntry 是总览里的一条规则，带上用户、分组、账号的展示信息。
// Stale 表示账号已被移出该分组、已删除或分组已删除，规则不再有实际效果，只需要清理。
type UserAccountRestrictionEntry struct {
	UserID             int64     `json:"user_id"`
	UserEmail          string    `json:"user_email"`
	UserStatus         string    `json:"user_status"`
	GroupID            int64     `json:"group_id"`
	GroupName          string    `json:"group_name"`
	GroupPlatform      string    `json:"group_platform"`
	AccountID          int64     `json:"account_id"`
	AccountName        string    `json:"account_name"`
	AccountPlatform    string    `json:"account_platform"`
	AccountStatus      string    `json:"account_status"`
	AccountSchedulable bool      `json:"account_schedulable"`
	Stale              bool      `json:"stale"`
	CreatedAt          time.Time `json:"created_at"`
}

// UserAccountRestrictionKey 精确定位一条规则。
type UserAccountRestrictionKey struct {
	UserID    int64 `json:"user_id"`
	GroupID   int64 `json:"group_id"`
	AccountID int64 `json:"account_id"`
}

// UserAccountRestrictionFilter 总览的筛选条件，零值表示不筛选。
// Search 同时匹配用户邮箱、账号名称和分组名称。
type UserAccountRestrictionFilter struct {
	Page      int
	PageSize  int
	UserID    int64
	GroupID   int64
	AccountID int64
	Search    string
	StaleOnly bool
}
