# Changelog

## 0.1.14

- 修复安装计划中新增模型槽位的环境变量解析，例如 `METIS_STT_0_MODEL`。

## 0.1.13

- 同步平台模型契约：新增 `stt`、`tts`、`image`、`moderation`、`realtime` 插槽及环境变量，支持 `llm` 的 `audio` 特性。

## 0.1.12

- 浏览器 SDK 类型增加 `ui.openPopup` 与 `popup.isPopup`/`data`/`close`/`cancel`（ADR-0095）：以同源弹出窗口打开应用自己的页面并交换数据；说明应用独立打开时选人与授权弹窗为弹出窗口，可能返回 `POPUP_BLOCKED`。

## 0.1.11

- manifest 增加 `permissions`：应用功能权限点（可声明数据范围）、预置角色（`grant_on_enable`）和组织目录访问 `directory`（ADR-0094）。
- 增加 `ParsePrincipal`、`ValidExceptPrincipal`、`Can`、`Scope`、`ScopeAllows`、`GrantMatches`、`HighestLevel` 及所有 SDK 共用的 `fixtures/access.json`。
- 运行时 proto 同步应用权限查询、组织目录、负责人链、主体解析和目录变更事件接口；`AppUser` 增加组织、用户组和职务。
- 浏览器 SDK 类型增加 `ui.pickPrincipals`、`ui.editGrants`、`ui.openPermissionSettings`、`access`、判断函数和 `directory`。

## 0.1.10

- Web HTTP endpoint 增加 `standalone`：声明后浏览器直接打开应用链接不再跳转回 Workspace；Service 应用声明时拒绝。
- 运行时 proto 同步平台当前接口，新增应用身份令牌签发、校验和应用用户读取。
- 浏览器 SDK 类型补齐版本、依赖解析字段、`ui`、`on` 和 `auth.login`。

## Unreleased

- Settings now require an explicit `default`; empty defaults remain representable
  for secret settings, and `ValidateSettings`/`ModelSlotsFromManifest` are
  available to developer tooling.
- Expose `ValidateManifest` so lightweight preflight and MPK gates share the
  same manifest validation entry point.
- `Mount` 改为 `source + subpath`，统一六类 managed mount root，并支持 overlay 文件和目录挂载。
- 增加 manifest service lifecycle；源 Compose 不再允许 `restart` 或标准 `x-metis`。
- 从镜像 Config.Volumes 提取 volume facts，未显式绑定的 image volume 返回 `MPK-VOLUME-UNMANAGED`。
- 更新 deployment、安装计划、CLI inspect 所需的挂载展开和运行时目录事实。

## 0.1.4

- 拒绝 `${METIS_DIR_*}` 旧宿主目录占位符，避免旧路径契约被原样注入容器。
- 保留 MPK 和部署包中的 overlay 文件、嵌套目录及空目录条目，确保目录挂载在升级和重部署时一致。

## 0.1.2

- 要求常驻 Compose service 声明 `restart: unless-stopped`，并允许显式标记一次性 service。
- 增加 `MPK-COMPOSE-RESTART` 门禁规则。
- 收紧 overlay source 契约：只接受规范化的 `./overlay` 或 `./overlay/...`，并支持文件、子目录和整棵 overlay 目录挂载。
- 安装计划改为在应用 scope 下生成相对沙箱 source，移除 `METIS_DIR_*` 环境变量和宿主机绝对路径。
- 公开门禁规则与平台同步，补充路径越界、非规范化 source 和 overlay 根目录回归测试。

## 0.1.0

- 首次公开发布。
