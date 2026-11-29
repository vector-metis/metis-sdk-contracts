package contract

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// permissionManifest 生成带 permissions 段的最小 Web manifest，extra 为 permissions 下的 YAML。
func permissionManifest(extra string) []byte {
	return []byte(`schema_version: 1
id: perm-app-a7x2m
version: 1.0.0
display_name: Permission App
type: web
arch: [amd64]
dependencies: []
services:
  web:
    lifecycle: {restart: unless-stopped}
    endpoints:
      - {name: web, protocol: http, container_port: 8080}
` + extra)
}

func parsePermissionManifest(t *testing.T, extra string) (Manifest, error) {
	t.Helper()
	var manifest Manifest
	if err := yaml.Unmarshal(permissionManifest(extra), &manifest); err != nil {
		return manifest, err
	}
	return manifest, manifest.validateIdentity()
}

// TestManifestPermissionsAccepted 验证完整声明被解析，未声明时保持零值。
func TestManifestPermissionsAccepted(t *testing.T) {
	manifest, err := parsePermissionManifest(t, "")
	if err != nil || !manifest.Permissions.IsZero() {
		t.Fatalf("manifest without permissions = %+v, err = %v", manifest.Permissions, err)
	}
	manifest, err = parsePermissionManifest(t, `permissions:
  directory: true
  items:
    - {key: ticket.view, name: 查看工单, description: 查看列表和详情, data_scope: true}
    - {key: ticket.export, name: 导出工单}
  roles:
    - {key: agent, name: 客服, permissions: [ticket.view], grant_on_enable: members}
    - {key: admin, name: 管理员, permissions: [ticket.view, ticket.export], grant_on_enable: tenant_admins}
`)
	if err != nil {
		t.Fatal(err)
	}
	got := manifest.Permissions
	if !got.Directory || len(got.Items) != 2 || !got.Items[0].DataScope || got.Items[1].DataScope || len(got.Roles) != 2 || got.Roles[1].GrantOnEnable != GrantOnEnableTenantAdmins {
		t.Fatalf("permissions = %+v", got)
	}
}

// TestManifestPermissionsRejected 覆盖每一条拒绝规则，并确认归入同一门禁规则编号。
func TestManifestPermissionsRejected(t *testing.T) {
	longName := strings.Repeat("名", 33)
	cases := map[string]string{
		"bad key":          "permissions:\n  items:\n    - {key: Ticket.View, name: x}\n",
		"too deep key":     "permissions:\n  items:\n    - {key: a.b.c.d.e, name: x}\n",
		"duplicate key":    "permissions:\n  items:\n    - {key: a, name: x}\n    - {key: a, name: y}\n",
		"empty name":       "permissions:\n  items:\n    - {key: a, name: ''}\n",
		"long name":        "permissions:\n  items:\n    - {key: a, name: " + longName + "}\n",
		"undeclared ref":   "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: [b]}\n",
		"empty role":       "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: []}\n",
		"duplicate ref":    "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: [a, a]}\n",
		"duplicate role":   "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: [a]}\n    - {key: r, name: S, permissions: [a]}\n",
		"bad role key":     "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: R!, name: R, permissions: [a]}\n",
		"bad grant target": "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: [a], grant_on_enable: everyone}\n",
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := parsePermissionManifest(t, extra)
			var ruleErr *gateRuleError
			if err == nil || !errors.As(err, &ruleErr) || ruleErr.rule != "MPK-MANIFEST-PERMISSIONS" {
				t.Fatalf("err = %v, want MPK-MANIFEST-PERMISSIONS", err)
			}
		})
	}
}

// TestManifestPermissionsRejectUnknownKeys 保证 permissions 段与其他段一样是封闭结构。
func TestManifestPermissionsRejectUnknownKeys(t *testing.T) {
	for name, extra := range map[string]string{
		"section": "permissions:\n  resources: []\n",
		"item":    "permissions:\n  items:\n    - {key: a, name: x, level: viewer}\n",
		"role":    "permissions:\n  items:\n    - {key: a, name: x}\n  roles:\n    - {key: r, name: R, permissions: [a], scope: tenant}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parsePermissionManifest(t, extra); err == nil || !strings.Contains(err.Error(), "unknown field") {
				t.Fatalf("err = %v, want unknown field", err)
			}
		})
	}
}

// TestManifestPermissionsLimits 验证数量上限。
func TestManifestPermissionsLimits(t *testing.T) {
	var builder strings.Builder
	builder.WriteString("permissions:\n  items:\n")
	for index := range MaxPermissionItems + 1 {
		builder.WriteString("    - {key: p" + strings.Repeat("x", index%5) + "_" + strconv.Itoa(index) + ", name: x}\n")
	}
	if _, err := parsePermissionManifest(t, builder.String()); err == nil || !strings.Contains(err.Error(), "at most 200") {
		t.Fatalf("err = %v", err)
	}
}
