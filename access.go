package contract

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

/* 应用权限判断函数（ADR-0094 §4.6、§5、§6）。
平台、四种后端 SDK 与浏览器 SDK 对 fixtures/access.json 中的同一组用例必须给出相同结果。
所有 64 位 ID 使用十进制字符串，与 Runtime API 的 JSON 一致。 */

// Principal 是解析后的主体写法（§6.2）。
type Principal struct {
	// Type 是 user、org、group、tenant、role 或 app。
	Type string
	// ID 是 user、org、group、role 的数值 ID；tenant 与 app 为 0。
	ID int64
	// AppID 只用于 app 主体。
	AppID string
	// IncludeChildren 表示 org:N/*。
	IncludeChildren bool
}

// String 返回主体的规范写法。
func (principal Principal) String() string {
	switch principal.Type {
	case "tenant":
		return "tenant"
	case "app":
		return "app:" + principal.AppID
	case "org":
		if principal.IncludeChildren {
			return "org:" + strconv.FormatInt(principal.ID, 10) + "/*"
		}
	}
	return principal.Type + ":" + strconv.FormatInt(principal.ID, 10)
}

// ParsePrincipal 解析主体写法；ID 必须是不带前导零的正十进制数。
func ParsePrincipal(value string) (Principal, bool) {
	if value == "tenant" {
		return Principal{Type: "tenant"}, true
	}
	kind, rest, found := strings.Cut(value, ":")
	if !found {
		return Principal{}, false
	}
	switch kind {
	case "app":
		if !targetAppIDPattern.MatchString(rest) {
			return Principal{}, false
		}
		return Principal{Type: "app", AppID: rest}, true
	case "org":
		children := strings.HasSuffix(rest, "/*")
		id, ok := parsePrincipalID(strings.TrimSuffix(rest, "/*"))
		return Principal{Type: "org", ID: id, IncludeChildren: children}, ok
	case "user", "group", "role":
		id, ok := parsePrincipalID(rest)
		return Principal{Type: kind, ID: id}, ok
	}
	return Principal{}, false
}

func parsePrincipalID(value string) (int64, bool) {
	if value == "" || value[0] == '0' || len(value) > 19 {
		return 0, false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

// ValidExceptPrincipal 判断主体能否出现在数据授权的 except 中：只允许 org、org/*、group、user。
func ValidExceptPrincipal(value string) bool {
	principal, ok := ParsePrincipal(value)
	return ok && (principal.Type == "org" || principal.Type == "group" || principal.Type == "user")
}

// DataScope 是一个数据范围权限点的计算结果（§5.4）。
type DataScope struct {
	All             bool     `json:"all"`
	Self            bool     `json:"self"`
	OrgIDs          []string `json:"orgIds"`
	AllExceptOrgIDs []string `json:"allExceptOrgIds"`
}

// AppAccess 是 Runtime API 返回的用户应用权限（§4.6）。
type AppAccess struct {
	UserID      string               `json:"userId"`
	TenantID    string               `json:"tenantId"`
	Permissions []string             `json:"permissions"`
	Scopes      map[string]DataScope `json:"scopes"`
	Principals  []string             `json:"principals"`
	Revision    string               `json:"revision"`
}

// DataGrant 是应用数据库中的一条数据授权（§6.3），判断只需要这些字段。
type DataGrant struct {
	Principal string     `json:"principal"`
	Level     string     `json:"level"`
	Except    []string   `json:"except,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// Can 判断用户是否拥有功能权限点。
func Can(access AppAccess, key string) bool {
	return slices.Contains(access.Permissions, key)
}

// Scope 返回数据范围权限点的范围；用户没有该权限点时返回空范围（不允许任何数据）。
func Scope(access AppAccess, key string) DataScope {
	if !Can(access, key) {
		return DataScope{}
	}
	return access.Scopes[key]
}

// ScopeAllows 按 §5.4 判断单条数据是否在范围内，与推荐 SQL 条件等价：
// (all 且 (无归属组织 或 归属组织不在 allExceptOrgIds)) 或 (self 且 归属用户是本人) 或 归属组织在 orgIds。
// ownerUserID、ownerOrgID 为空或 "0" 表示没有归属。
func ScopeAllows(scope DataScope, ownerUserID, ownerOrgID, userID string) bool {
	ownerOrg := normalizeOwner(ownerOrgID)
	if scope.All && (ownerOrg == "" || !slices.Contains(scope.AllExceptOrgIDs, ownerOrg)) {
		return true
	}
	if owner := normalizeOwner(ownerUserID); scope.Self && owner != "" && owner == normalizeOwner(userID) {
		return true
	}
	return ownerOrg != "" && slices.Contains(scope.OrgIDs, ownerOrg)
}

func normalizeOwner(value string) string {
	value = strings.TrimSpace(value)
	if value == "0" {
		return ""
	}
	return value
}

// GrantMatches 按 §6.4 判断一条数据授权对当前用户是否命中：
// principal 在主体展开中、except 中没有任何一项在主体展开中、且未过期（expiresAt 严格晚于 now）。
func GrantMatches(grant DataGrant, principals []string, now time.Time) bool {
	if grant.ExpiresAt != nil && !grant.ExpiresAt.After(now) {
		return false
	}
	if !slices.Contains(principals, grant.Principal) {
		return false
	}
	for _, except := range grant.Except {
		if slices.Contains(principals, except) {
			return false
		}
	}
	return true
}

// HighestLevel 返回命中授权中的最高级别；levels 由应用按从低到高给出，不在 levels 中的级别忽略。
// 没有命中时返回空字符串。
func HighestLevel(grants []DataGrant, principals []string, levels []string, now time.Time) string {
	best := -1
	for _, grant := range grants {
		position := slices.Index(levels, grant.Level)
		if position > best && GrantMatches(grant, principals, now) {
			best = position
		}
	}
	if best < 0 {
		return ""
	}
	return levels[best]
}
