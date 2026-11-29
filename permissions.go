package contract

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

// permissionKeyPattern 限定应用权限点短键：一到四段小写标识，用点分隔，例如 ticket.export。
var permissionKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){0,3}$`)

// permissionRoleKeyPattern 限定预置角色键，只在本应用内唯一。
var permissionRoleKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

const (
	// MaxPermissionItems 是单个应用可声明的权限点上限。
	MaxPermissionItems = 200
	// MaxPermissionRoles 是单个应用可声明的预置角色上限。
	MaxPermissionRoles = 32
)

// GrantOnEnable 是租户开通应用时为预置角色自动创建授予的对象闭集。
type GrantOnEnable string

const (
	// GrantOnEnableMembers 表示为租户全部有效成员创建授予。
	GrantOnEnableMembers GrantOnEnable = "members"
	// GrantOnEnableTenantAdmins 表示为持有租户管理员系统角色的成员创建授予。
	GrantOnEnableTenantAdmins GrantOnEnable = "tenant_admins"
)

// Permissions 是应用自身权限模型的声明（ADR-0094）。
// 平台据此登记权限点和预置角色，并决定应用能否访问租户组织目录。
// 应用的数据类型、动作和数据授权级别不在这里声明，由应用自行定义。
type Permissions struct {
	// Directory 表示应用需要读取组织目录并使用平台托管的选人与授权弹窗。
	// 声明即默认允许，平台管理员可以对单个应用关闭。
	Directory bool `yaml:"directory,omitempty" json:"directory,omitempty"`
	// Items 是应用声明的功能权限点。
	Items []PermissionItem `yaml:"items,omitempty" json:"items,omitempty"`
	// Roles 是应用声明的预置角色，只能引用 Items 中的权限点。
	Roles []PermissionRole `yaml:"roles,omitempty" json:"roles,omitempty"`
}

// PermissionItem 是一个应用功能权限点。
type PermissionItem struct {
	// Key 是应用内唯一短键；平台内部以 <app_id>:<key> 保存。
	Key string `yaml:"key" json:"key"`
	// Name 是授予界面显示的名称。
	Name string `yaml:"name" json:"name"`
	// Description 是可选的补充说明。
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	// DataScope 为 true 时，授予可以选择数据范围并带数据排除。
	DataScope bool `yaml:"data_scope,omitempty" json:"dataScope,omitempty"`
}

// PermissionRole 是应用声明的预置角色。
type PermissionRole struct {
	// Key 是应用内唯一的角色键，升级时据此同步同一角色。
	Key string `yaml:"key" json:"key"`
	// Name 是角色显示名称。
	Name string `yaml:"name" json:"name"`
	// Description 是可选的补充说明。
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	// Permissions 是角色包含的权限点短键。
	Permissions []string `yaml:"permissions" json:"permissions"`
	// GrantOnEnable 声明租户开通应用时自动创建的授予对象；为空表示不自动授予。
	GrantOnEnable GrantOnEnable `yaml:"grant_on_enable,omitempty" json:"grantOnEnable,omitempty"`
}

// IsZero 返回应用是否没有声明任何权限内容；未声明的应用保持原有行为。
func (permissions Permissions) IsZero() bool {
	return !permissions.Directory && len(permissions.Items) == 0 && len(permissions.Roles) == 0
}

// validatePermissions 校验权限声明的闭集、唯一性和引用关系。
// 错误统一归入 MPK-MANIFEST-PERMISSIONS 门禁规则，CLI、平台和商店共享同一结论。
func validatePermissions(permissions Permissions) error {
	fail := func(format string, args ...any) error {
		return withGateRule("MPK-MANIFEST-PERMISSIONS", fmt.Errorf("manifest: "+format, args...))
	}
	if len(permissions.Items) > MaxPermissionItems {
		return fail("permissions.items contains at most %d items", MaxPermissionItems)
	}
	if len(permissions.Roles) > MaxPermissionRoles {
		return fail("permissions.roles contains at most %d roles", MaxPermissionRoles)
	}
	keys := make(map[string]struct{}, len(permissions.Items))
	for index, item := range permissions.Items {
		if len(item.Key) > 64 || !permissionKeyPattern.MatchString(item.Key) {
			return fail("permissions.items[%d].key must match %s and be at most 64 characters", index, permissionKeyPattern.String())
		}
		if _, exists := keys[item.Key]; exists {
			return fail("duplicate permission key %q", item.Key)
		}
		keys[item.Key] = struct{}{}
		if err := validatePermissionText("permissions.items", index, item.Name, item.Description); err != nil {
			return fail("%s", err.Error())
		}
	}
	roleKeys := make(map[string]struct{}, len(permissions.Roles))
	for index, role := range permissions.Roles {
		if !permissionRoleKeyPattern.MatchString(role.Key) {
			return fail("permissions.roles[%d].key must match %s", index, permissionRoleKeyPattern.String())
		}
		if _, exists := roleKeys[role.Key]; exists {
			return fail("duplicate permission role %q", role.Key)
		}
		roleKeys[role.Key] = struct{}{}
		if err := validatePermissionText("permissions.roles", index, role.Name, role.Description); err != nil {
			return fail("%s", err.Error())
		}
		if len(role.Permissions) == 0 {
			return fail("permissions.roles[%d] must include at least one permission", index)
		}
		seen := make(map[string]struct{}, len(role.Permissions))
		for _, key := range role.Permissions {
			if _, declared := keys[key]; !declared {
				return fail("permissions.roles[%d] references undeclared permission %q", index, key)
			}
			if _, duplicated := seen[key]; duplicated {
				return fail("permissions.roles[%d] lists permission %q twice", index, key)
			}
			seen[key] = struct{}{}
		}
		switch role.GrantOnEnable {
		case "", GrantOnEnableMembers, GrantOnEnableTenantAdmins:
		default:
			return fail("permissions.roles[%d].grant_on_enable must be members or tenant_admins", index)
		}
	}
	return nil
}

// validatePermissionText 校验显示名称和说明的长度，长度按字符而不是字节计算。
func validatePermissionText(field string, index int, name, description string) error {
	if count := utf8.RuneCountInString(name); count == 0 || count > 32 {
		return fmt.Errorf("%s[%d].name must be 1-32 characters", field, index)
	}
	if utf8.RuneCountInString(description) > 200 {
		return fmt.Errorf("%s[%d].description must be at most 200 characters", field, index)
	}
	return nil
}
