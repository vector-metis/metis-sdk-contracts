// Package contract 保存平台和商店共享的唯一包结构与规则；模块必须保持极薄，禁止导入任一服务实现。
package contract

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

var endpointNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var manifestPlaceholderPattern = regexp.MustCompile(`\$\{([A-Z0-9_]+)\}`)
var modelSlotPattern = regexp.MustCompile(`^(llm|embedding|rerank|stt|tts|image|moderation|realtime)\.[0-9]+$`)
var providedNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// 支持的架构和能力名称是封闭集合，消费方用于校验、界面展示和安装兼容性判断。
const (
	ArchAMD64 = "amd64"
	ArchARM64 = "arm64"
)

// ApplicationType 是应用运行形态的封闭集合；不同类型不能混用入口字段。
type ApplicationType string

const (
	// ApplicationTypeWeb 表示具有一个 HTTP/WebSocket 主入口的应用。
	ApplicationTypeWeb ApplicationType = "web"
	// ApplicationTypeService 表示只向其他应用提供原始 TCP/UDP 能力的应用。
	ApplicationTypeService ApplicationType = "service"
)

// EndpointProtocol 是 Service endpoint 可以声明的传输协议闭集。
type EndpointProtocol string

const (
	// EndpointProtocolTCP 表示面向连接的 TCP 字节流。
	EndpointProtocolTCP EndpointProtocol = "tcp"
	// EndpointProtocolUDP 表示保持数据报边界的 UDP 传输。
	EndpointProtocolUDP EndpointProtocol = "udp"
	// EndpointProtocolHTTP 表示 HTTP、WebSocket、SSE 和流式 HTTP 入口。
	EndpointProtocolHTTP EndpointProtocol = "http"
)

// ServiceEndpoint 描述 Service 应用在一个 Compose service 上公开的具名端点。
type ServiceEndpoint struct {
	// Name 是依赖方用于发现端点的应用内唯一名称。
	Name string `yaml:"name" json:"name"`
	// Service 是承载端点的 Compose service 名称。
	Service string `yaml:"service" json:"service"`
	// Protocol 是端点使用的原始传输协议。
	Protocol EndpointProtocol `yaml:"protocol" json:"protocol"`
	// ContainerPort 是容器内监听端口，不是 Worker 或 Master 的分配端口。
	ContainerPort int `yaml:"container_port" json:"containerPort"`
	// PublicPaths 是无需平台登录和应用授权即可访问的应用内 HTTP 路径前缀。
	// 空列表保持默认平台鉴权；根路径 / 表示整个应用入口公开。
	PublicPaths []string `yaml:"public_paths,omitempty" json:"publicPaths,omitempty"`
	// Standalone 表示应用页面可以脱离 Workspace 外壳在浏览器中直接打开。
	// 默认 false：浏览器直接打开应用链接时平台跳转回 Workspace；平台鉴权不受影响。
	Standalone bool `yaml:"standalone,omitempty" json:"standalone,omitempty"`
}

// EnvironmentSource 描述 service 环境变量的唯一来源。
// Value 和 Setting 在 manifest 中互斥；平台只在安装时解析 setting。
type EnvironmentSource struct {
	Value   *string `yaml:"value,omitempty" json:"value,omitempty"`
	Setting *string `yaml:"setting,omitempty" json:"setting,omitempty"`
}

// Mount 描述平台生成的沙箱或 overlay 挂载。
type Mount struct {
	Source   string `yaml:"source" json:"source"`
	Subpath  string `yaml:"subpath,omitempty" json:"subpath,omitempty"`
	Target   string `yaml:"target" json:"target"`
	ReadOnly bool   `yaml:"read_only,omitempty" json:"readOnly,omitempty"`
}

// ServiceLifecycle 描述 Master 对 Compose service 的期望生命周期。
// 常驻 service 必须显式声明 unless-stopped；oneshot service 由平台生成 restart: no。
type ServiceLifecycle struct {
	Restart  string `yaml:"restart,omitempty" json:"restart,omitempty"`
	Oneshot  bool   `yaml:"oneshot,omitempty" json:"oneshot,omitempty"`
	Required *bool  `yaml:"required,omitempty" json:"required,omitempty"`
}

// MCPProvider 声明应用提供给平台 MCP 注册中心的一个 MCP 服务。
// Endpoint 必须引用 manifest.services 中的 endpoint 名称；Path 是应用容器内的
// MCP Streamable HTTP 路径。治理属性（范围、受限和授权）不属于 MPK 声明，
// 由平台目录在安装后维护。
type MCPProvider struct {
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"`
	Endpoint    string `yaml:"endpoint" json:"endpoint"`
	Path        string `yaml:"path" json:"path"`
}

// Provides 是应用对外提供的智能体接口声明。
// 使用方不在 manifest 中声明依赖，平台在运行时目录中发现并按策略授权。
type Provides struct {
	MCP    []MCPProvider `yaml:"mcp,omitempty" json:"mcp,omitempty"`
	Skills []string      `yaml:"skills,omitempty" json:"skills,omitempty"`
}

// IsRequired 返回服务是否参与 Master 的必需服务门禁；省略时保持常驻服务默认必需。
func (lifecycle ServiceLifecycle) IsRequired() bool {
	return lifecycle.Required == nil || *lifecycle.Required
}

// CapabilityRequest 是 service 对平台能力的最小声明。
// slots 只对 model-gateway 有意义，其余能力必须使用空对象。
type CapabilityRequest struct {
	Slots []string `yaml:"slots,omitempty" json:"slots,omitempty"`
	// Settings 只对 runtime-config 有意义，列出该 service 可通过 Runtime Config 读取的 setting key。
	Settings []string `yaml:"settings,omitempty" json:"settings,omitempty"`
	// Events 只对 runtime-config 有意义；值是容器内直接执行的 argv，不经过 shell。
	Events map[string][]string `yaml:"events,omitempty" json:"events,omitempty"`
}

// ModelSlot 是 manifest 顶层声明的模型插槽。
type ModelSlot struct {
	Interface  string   `yaml:"interface" json:"interface"`
	Traits     []string `yaml:"traits,omitempty" json:"traits,omitempty"`
	Dimensions int      `yaml:"dimensions,omitempty" json:"dimensions,omitempty"`
	Required   *bool    `yaml:"required,omitempty" json:"required,omitempty"`
}

// ModelTraits 是允许声明的模型特性能力闭集。
var ModelTraits = map[string]struct{}{
	"vision":   {},
	"thinking": {},
	"tools":    {},
	// audio 表示对话接口接受音频输入（ADR-0097）。
	"audio": {},
}

// IsSlotRequired 判断模型插槽是否必选。
// 规则：若 slot.Required != nil 则使用显式配置；否则主槽（以 .0 结尾）默认为必选，扩展槽（如 .1 ~ .9）默认为可选。
func IsSlotRequired(slotName string, slot ModelSlot) bool {
	if slot.Required != nil {
		return *slot.Required
	}
	return strings.HasSuffix(slotName, ".0")
}

// ManifestService 是 manifest.services 中的单个 Compose service 声明。
type ManifestService struct {
	Endpoints    []ServiceEndpoint            `yaml:"endpoints" json:"endpoints"`
	Environment  map[string]EnvironmentSource `yaml:"environment" json:"environment"`
	Mounts       []Mount                      `yaml:"mounts" json:"mounts"`
	Capabilities map[string]CapabilityRequest `yaml:"capabilities" json:"capabilities"`
	Lifecycle    ServiceLifecycle             `yaml:"lifecycle" json:"lifecycle"`
}

// Capabilities 是应用唯一允许请求的平台资源闭集。
var Capabilities = map[string]struct{}{
	"object-storage":   {},
	"model-gateway":    {},
	"platform-api":     {},
	"runtime-config":   {},
	"compose-override": {},
}

// RuntimeConfigEvents 是运行配置变化通知的稳定事件闭集。
var RuntimeConfigEvents = map[string]struct{}{
	"model_slot_changed":     {},
	"model_metadata_changed": {},
	"setting_changed":        {},
	"storage_changed":        {},
	"tenant_changed":         {},
	"feature_changed":        {},
}

// ModelInterfaces 是 MPK v1 声明模型 slot 时允许的透传协议闭集。
// 平台网关按路径透传，不在这些接口之间做协议转换。
var ModelInterfaces = map[string]map[string]struct{}{
	"llm": {
		"openai.chat.completions": {},
		"openai.responses":        {},
		"anthropic.messages":      {},
	},
	"embedding": {"openai.embeddings": {}},
	"rerank":    {"openai.rerank": {}},
	// 语音、图片、审核与实时接口（ADR-0097）。
	// 语音转文字可走标准转写，或经对话接口发送音频（ADR-0098），网关不在二者之间转换。
	"stt":        {"openai.audio.transcriptions": {}, "openai.chat.completions": {}},
	"tts":        {"openai.audio.speech": {}},
	"image":      {"openai.images.generations": {}, "openai.images.edits": {}},
	"moderation": {"openai.moderations": {}},
	"realtime":   {"openai.realtime": {}},
}

// IsModelPlaceholder 判断环境占位符是否属于某个模型插槽（METIS_<类型>_<序号>_...）。
func IsModelPlaceholder(name string) bool {
	for modelType := range ModelInterfaces {
		if strings.HasPrefix(name, "METIS_"+strings.ToUpper(modelType)+"_") {
			return true
		}
	}
	return false
}

// Dependency 表示 MPK 依赖的另一个应用；可选依赖安装时可缺失，必选依赖不可缺失。
type Dependency struct {
	ID       string `yaml:"id" json:"id"`
	Alias    string `yaml:"alias" json:"alias"`
	Required bool   `yaml:"required" json:"required"`
	// Version 是必填的有限 SemVer 约束，例如 ^1.2.0 或 >=1.2.0 <2.0.0。
	Version string `yaml:"version" json:"version"`
}

// Manifest 是保存在 MPK 包根的完整声明式元数据。
type Manifest struct {
	SchemaVersion      int             `yaml:"schema_version" json:"schemaVersion"`
	ID                 string          `yaml:"id" json:"id"`
	Version            string          `yaml:"version" json:"version"`
	DisplayName        string          `yaml:"display_name" json:"displayName"`
	Type               ApplicationType `yaml:"type" json:"type"`
	Description        string          `yaml:"description,omitempty" json:"description,omitempty"`
	IntegrationDocsURL string          `yaml:"integration_docs_url,omitempty" json:"integrationDocsUrl,omitempty"`
	Screenshots        []string        `yaml:"screenshots,omitempty" json:"screenshots,omitempty"`
	Architectures      []string        `yaml:"arch" json:"arch"`
	// Capabilities 是从 Services 去重派生的应用能力视图，不接受 manifest 顶层输入。
	Capabilities []string                   `yaml:"-" json:"capabilities"`
	Dependencies []Dependency               `yaml:"dependencies" json:"dependencies"`
	Settings     []Setting                  `yaml:"settings" json:"settings"`
	Models       map[string]ModelSlot       `yaml:"models" json:"models"`
	Services     map[string]ManifestService `yaml:"services" json:"services"`
	Provides     Provides                   `yaml:"provides,omitempty" json:"provides,omitempty"`
	// Permissions 是应用自身的功能权限、预置角色和目录访问声明（ADR-0094）。
	Permissions Permissions `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}

// ComposeService 只包含确定性校验所需字段；未知字段保留在原始 map 中，Agent 可原样写出 Compose 模板。
type ComposeService struct {
	Image       string            `yaml:"image,omitempty"`
	Ports       []string          `yaml:"ports,omitempty"`
	NetworkMode string            `yaml:"network_mode,omitempty"`
	ExtraHosts  []string          `yaml:"extra_hosts,omitempty"`
	Environment map[string]string `yaml:"environment,omitempty"`
	Volumes     []string          `yaml:"volumes,omitempty"`
	Labels      any               `yaml:"labels,omitempty"`
}

type composeDocument struct {
	Services map[string]ComposeService `yaml:"services"`
}

type manifestForDecode struct {
	SchemaVersion      *int                        `yaml:"schema_version"`
	ID                 *string                     `yaml:"id"`
	Version            *string                     `yaml:"version"`
	DisplayName        *string                     `yaml:"display_name"`
	Type               *ApplicationType            `yaml:"type"`
	Description        *string                     `yaml:"description"`
	IntegrationDocsURL *string                     `yaml:"integration_docs_url"`
	Screenshots        *[]string                   `yaml:"screenshots"`
	Architectures      *[]string                   `yaml:"arch"`
	Capabilities       *[]string                   `yaml:"capabilities"`
	Dependencies       *[]Dependency               `yaml:"dependencies"`
	Settings           *map[string]Setting         `yaml:"settings"`
	Models             *map[string]ModelSlot       `yaml:"models"`
	Services           *map[string]ManifestService `yaml:"services"`
	Provides           *Provides                   `yaml:"provides"`
	Permissions        *Permissions                `yaml:"permissions"`
	PrimaryService     *string                     `yaml:"primary_service"`
	ContainerPort      *int                        `yaml:"container_port"`
	Endpoints          *[]ServiceEndpoint          `yaml:"endpoints"`
}

func (m *Manifest) UnmarshalYAML(value *yaml.Node) error {
	if err := rejectUnknownManifestFields(value); err != nil {
		return err
	}
	var raw manifestForDecode
	if err := value.Decode(&raw); err != nil {
		return err
	}
	if raw.SchemaVersion == nil || *raw.SchemaVersion != 1 {
		return fmt.Errorf("manifest: schema_version must be 1")
	}
	if raw.ID == nil || raw.Version == nil || raw.DisplayName == nil || raw.Type == nil || raw.Architectures == nil || raw.Dependencies == nil || raw.Services == nil {
		return fmt.Errorf("manifest: id, version, display_name, type, arch, dependencies and services are required")
	}
	if raw.Capabilities != nil {
		return fmt.Errorf("manifest: top-level capabilities is not allowed; declare capabilities per service")
	}
	if raw.PrimaryService != nil || raw.ContainerPort != nil || raw.Endpoints != nil {
		return fmt.Errorf("manifest: primary_service, container_port and endpoints are legacy fields; declare endpoints under services")
	}
	m.SchemaVersion = *raw.SchemaVersion
	m.ID = *raw.ID
	m.Version = *raw.Version
	m.DisplayName = *raw.DisplayName
	m.Type = *raw.Type
	m.Description = stringOr(raw.Description)
	m.IntegrationDocsURL = stringOr(raw.IntegrationDocsURL)
	m.Screenshots = sliceOr(raw.Screenshots)
	m.Architectures = *raw.Architectures
	m.Capabilities = nil
	m.Dependencies = *raw.Dependencies
	if raw.Settings != nil {
		m.Settings = make([]Setting, 0, len(*raw.Settings))
		for key, setting := range *raw.Settings {
			setting.Key = key
			m.Settings = append(m.Settings, setting)
		}
		slices.SortFunc(m.Settings, func(left, right Setting) int { return strings.Compare(left.Key, right.Key) })
	}
	if raw.Models != nil {
		m.Models = *raw.Models
	} else {
		m.Models = map[string]ModelSlot{}
	}
	m.Services = *raw.Services
	if raw.Provides != nil {
		m.Provides = *raw.Provides
	}
	if raw.Permissions != nil {
		m.Permissions = *raw.Permissions
	}
	for serviceName, service := range m.Services {
		if serviceName == "" {
			return fmt.Errorf("manifest: service name cannot be empty")
		}
		for index := range service.Endpoints {
			if service.Endpoints[index].Service == "" {
				service.Endpoints[index].Service = serviceName
			}
		}
		m.Services[serviceName] = service
	}
	return nil
}

// rejectUnknownManifestFields keeps the v1 YAML contract closed while allowing
// dynamic keys only where the schema explicitly defines a map (services,
// settings, models, environment and capabilities).
func rejectUnknownManifestFields(value *yaml.Node) error {
	if value.Kind == yaml.DocumentNode {
		value = value.Content[0]
	}
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("manifest: root must be a mapping")
	}
	if err := rejectMappingKeys(value, map[string]struct{}{
		"schema_version": {}, "id": {}, "version": {}, "display_name": {},
		"type": {}, "description": {}, "integration_docs_url": {}, "screenshots": {},
		"arch": {}, "capabilities": {}, "dependencies": {}, "settings": {},
		"models": {}, "services": {}, "primary_service": {}, "container_port": {}, "endpoints": {},
		"provides": {}, "permissions": {},
	}); err != nil {
		return err
	}
	for _, pair := range mappingPairs(value) {
		switch pair.key {
		case "dependencies":
			for _, item := range sequenceItems(pair.value) {
				if err := rejectMappingKeys(item, map[string]struct{}{"id": {}, "alias": {}, "required": {}, "version": {}}); err != nil {
					return err
				}
			}
		case "settings":
			for _, item := range mappingValues(pair.value) {
				if err := rejectMappingKeys(item, map[string]struct{}{"label": {}, "type": {}, "required": {}, "default": {}, "options": {}}); err != nil {
					return err
				}
			}
		case "models":
			for _, item := range mappingValues(pair.value) {
				if err := rejectMappingKeys(item, map[string]struct{}{
					"interface":  {},
					"traits":     {},
					"dimensions": {},
					"required":   {},
				}); err != nil {
					return err
				}
			}
		case "provides":
			for _, provider := range mappingValues(pair.value) {
				if err := rejectMappingKeys(provider, map[string]struct{}{"name": {}, "description": {}, "endpoint": {}, "path": {}}); err != nil {
					return err
				}
			}
		case "permissions":
			if err := rejectMappingKeys(pair.value, map[string]struct{}{"directory": {}, "items": {}, "roles": {}}); err != nil {
				return err
			}
			for _, permissionPair := range mappingPairs(pair.value) {
				switch permissionPair.key {
				case "items":
					for _, item := range sequenceItems(permissionPair.value) {
						if err := rejectMappingKeys(item, map[string]struct{}{"key": {}, "name": {}, "description": {}, "data_scope": {}}); err != nil {
							return err
						}
					}
				case "roles":
					for _, role := range sequenceItems(permissionPair.value) {
						if err := rejectMappingKeys(role, map[string]struct{}{"key": {}, "name": {}, "description": {}, "permissions": {}, "grant_on_enable": {}}); err != nil {
							return err
						}
					}
				}
			}
		case "services":
			for _, service := range mappingValues(pair.value) {
				if err := rejectMappingKeys(service, map[string]struct{}{"endpoints": {}, "environment": {}, "mounts": {}, "capabilities": {}, "lifecycle": {}}); err != nil {
					return err
				}
				for _, servicePair := range mappingPairs(service) {
					switch servicePair.key {
					case "endpoints":
						for _, endpoint := range sequenceItems(servicePair.value) {
							if err := rejectMappingKeys(endpoint, map[string]struct{}{"name": {}, "service": {}, "protocol": {}, "container_port": {}, "public_paths": {}, "standalone": {}}); err != nil {
								return err
							}
						}
					case "environment":
						for _, source := range mappingValues(servicePair.value) {
							if err := rejectMappingKeys(source, map[string]struct{}{"value": {}, "setting": {}}); err != nil {
								return err
							}
						}
					case "mounts":
						for _, mount := range sequenceItems(servicePair.value) {
							if err := rejectMappingKeys(mount, map[string]struct{}{"source": {}, "subpath": {}, "target": {}, "read_only": {}}); err != nil {
								return err
							}
						}
					case "lifecycle":
						if err := rejectMappingKeys(servicePair.value, map[string]struct{}{"restart": {}, "oneshot": {}, "required": {}}); err != nil {
							return err
						}
					case "capabilities":
						for _, capability := range mappingValues(servicePair.value) {
							if err := rejectMappingKeys(capability, map[string]struct{}{"slots": {}, "settings": {}, "events": {}}); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}

type manifestMappingPair struct {
	key   string
	value *yaml.Node
}

func mappingPairs(node *yaml.Node) []manifestMappingPair {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	result := make([]manifestMappingPair, 0, len(node.Content)/2)
	for index := 0; index+1 < len(node.Content); index += 2 {
		result = append(result, manifestMappingPair{key: node.Content[index].Value, value: node.Content[index+1]})
	}
	return result
}

func mappingValues(node *yaml.Node) []*yaml.Node {
	pairs := mappingPairs(node)
	result := make([]*yaml.Node, 0, len(pairs))
	for _, pair := range pairs {
		result = append(result, pair.value)
	}
	return result
}

func sequenceItems(node *yaml.Node) []*yaml.Node {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	return node.Content
}

func rejectMappingKeys(node *yaml.Node, allowed map[string]struct{}) error {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for _, pair := range mappingPairs(node) {
		if _, ok := allowed[pair.key]; !ok {
			return fmt.Errorf("manifest: unknown field %q", pair.key)
		}
	}
	return nil
}

func stringOr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sliceOr[T any](value *[]T) []T {
	if value == nil {
		return nil
	}
	return *value
}

func (m *Manifest) validateIdentity() error {
	if m.ID == "" || m.Version == "" || m.DisplayName == "" {
		return fmt.Errorf("manifest: id, version and display_name are required")
	}
	if err := ValidateVersion(m.Version); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	if m.SchemaVersion != 1 {
		return fmt.Errorf("manifest: schema_version must be 1")
	}
	if len(m.Services) == 0 {
		return fmt.Errorf("manifest: services are required")
	}
	switch m.Type {
	case ApplicationTypeWeb:
		if err := validateWebEndpoints(m.Services); err != nil {
			return err
		}
	case ApplicationTypeService:
		if err := validateServiceManifestEndpoints(m.Services); err != nil {
			return err
		}
	default:
		return fmt.Errorf("manifest: unsupported application type %q", m.Type)
	}
	if len(m.Architectures) == 0 {
		return fmt.Errorf("manifest: at least one architecture is required")
	}
	seenArch := make(map[string]struct{}, len(m.Architectures))
	for _, architecture := range m.Architectures {
		if architecture != ArchAMD64 && architecture != ArchARM64 {
			return fmt.Errorf("manifest: unsupported architecture %q", architecture)
		}
		if _, exists := seenArch[architecture]; exists {
			return fmt.Errorf("manifest: duplicate architecture %q", architecture)
		}
		seenArch[architecture] = struct{}{}
	}
	capabilities, err := validateServiceCapabilities(m.Services, m.Models, m.Settings)
	if err != nil {
		return err
	}
	if err := validateProvides(m.Type, m.Services, m.Provides); err != nil {
		return err
	}
	if err := validatePermissions(m.Permissions); err != nil {
		return err
	}
	m.Capabilities = capabilities
	if err := validateManifestSettings(m.Settings); err != nil {
		return err
	}
	if err := validateServiceEnvironment(m.Services, m.Settings); err != nil {
		return err
	}
	aliases := make(map[string]struct{}, len(m.Dependencies))
	dependencyIDs := make(map[string]struct{}, len(m.Dependencies))
	for index, dependency := range m.Dependencies {
		if dependency.ID == "" || dependency.Alias == "" || dependency.Version == "" {
			return fmt.Errorf("manifest: dependencies[%d] requires id, alias and version", index)
		}
		if err := ValidateDependencyConstraint(dependency.Version); err != nil {
			return fmt.Errorf("manifest: dependencies[%d] has invalid version constraint: %w", index, err)
		}
		if dependency.ID == m.ID {
			return fmt.Errorf("manifest: dependency %q references itself", dependency.ID)
		}
		if _, exists := aliases[dependency.Alias]; exists {
			return fmt.Errorf("manifest: duplicate dependency alias %q", dependency.Alias)
		}
		if _, exists := dependencyIDs[dependency.ID]; exists {
			return fmt.Errorf("manifest: duplicate dependency id %q", dependency.ID)
		}
		aliases[dependency.Alias] = struct{}{}
		dependencyIDs[dependency.ID] = struct{}{}
	}
	for _, dependency := range m.Dependencies {
		if _, conflicts := dependencyIDs[dependency.Alias]; conflicts && dependency.Alias != dependency.ID {
			return fmt.Errorf("manifest: dependency alias %q conflicts with another dependency id", dependency.Alias)
		}
	}
	return nil
}

// validateProvides 校验应用智能体接口声明，并把它限制在 manifest 已声明的端点上。
// 这里只校验开发者能在 MPK 中确定的事实；受限、范围和授权属于平台运行时治理。
func validateProvides(applicationType ApplicationType, services map[string]ManifestService, provides Provides) error {
	if len(provides.MCP) > 64 {
		return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: provides.mcp contains at most 64 servers"))
	}
	if len(provides.Skills) > 64 {
		return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: provides.skills contains at most 64 skills"))
	}
	endpoints := flattenEndpoints(services)
	endpointByName := make(map[string]ServiceEndpoint, len(endpoints))
	for _, endpoint := range endpoints {
		endpointByName[endpoint.Name] = endpoint
	}
	seenMCP := make(map[string]struct{}, len(provides.MCP))
	seenPaths := make(map[string]struct{}, len(provides.MCP))
	for index, provider := range provides.MCP {
		if !providedNamePattern.MatchString(provider.Name) {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: provides.mcp[%d].name must match %s", index, providedNamePattern.String()))
		}
		if _, exists := seenMCP[provider.Name]; exists {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: duplicate MCP provider %q", provider.Name))
		}
		seenMCP[provider.Name] = struct{}{}
		if strings.TrimSpace(provider.Description) == "" {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q description is required", provider.Name))
		}
		if len(provider.Description) > 1024 {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q description must be at most 1024 bytes", provider.Name))
		}
		endpoint, exists := endpointByName[provider.Endpoint]
		if !exists || strings.TrimSpace(provider.Endpoint) == "" {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q references unknown endpoint %q", provider.Name, provider.Endpoint))
		}
		if applicationType == ApplicationTypeWeb && endpoint.Protocol != EndpointProtocolHTTP {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q on web application must use an http endpoint", provider.Name))
		}
		if applicationType == ApplicationTypeService && endpoint.Protocol != EndpointProtocolTCP {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q on service application must use a tcp endpoint", provider.Name))
		}
		if err := validateMCPPath(provider.Path); err != nil {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q path: %w", provider.Name, err))
		}
		pathKey := provider.Endpoint + "\x00" + provider.Path
		if _, exists := seenPaths[pathKey]; exists {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: duplicate MCP provider path %q on endpoint %q", provider.Path, provider.Endpoint))
		}
		seenPaths[pathKey] = struct{}{}
		for _, candidate := range endpoint.PublicPaths {
			if MatchesPublicPath([]string{candidate}, provider.Path) || MatchesPublicPath([]string{provider.Path}, candidate) {
				return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: MCP provider %q path %q overlaps public path %q", provider.Name, provider.Path, candidate))
			}
		}
	}
	seenSkills := make(map[string]struct{}, len(provides.Skills))
	for index, skill := range provides.Skills {
		if !providedNamePattern.MatchString(skill) {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: provides.skills[%d] must match %s", index, providedNamePattern.String()))
		}
		if _, exists := seenSkills[skill]; exists {
			return withGateRule("MPK-MANIFEST-PROVIDES", fmt.Errorf("manifest: duplicate skill %q", skill))
		}
		seenSkills[skill] = struct{}{}
	}
	slices.Sort(provides.Skills)
	return nil
}

func validateMCPPath(value string) error {
	if value == "" || value[0] != '/' {
		return fmt.Errorf("must start with /")
	}
	if value == "/" {
		return fmt.Errorf("must not be /")
	}
	if len(value) > 256 {
		return fmt.Errorf("must be at most 256 bytes")
	}
	if strings.ContainsAny(value, "?#") {
		return fmt.Errorf("must not contain a query or fragment")
	}
	if strings.Contains(value, `\\`) {
		return fmt.Errorf("must not contain a backslash")
	}
	if strings.Contains(value, "%") {
		return fmt.Errorf("must not contain percent-encoding")
	}
	if path.Clean(value) != value {
		return fmt.Errorf("must be canonical without empty, current or parent segments")
	}
	return nil
}

// ValidateManifest 对外暴露与 MPK 门禁相同的 manifest 语义校验。
// 商店的轻量预检、平台安装和开发工具都必须调用这一入口，避免在完整包下载前
// 产生一套与实际 MPK 校验不同的“近似规则”。调用方应保存校验过程中补齐的
// 派生字段（例如 Capabilities 和规范化的 public_paths）。
func ValidateManifest(manifest *Manifest) error {
	if manifest == nil {
		return fmt.Errorf("manifest: manifest is required")
	}
	return manifest.validateIdentity()
}

func validateWebEndpoints(services map[string]ManifestService) error {
	count := 0
	for serviceName, service := range services {
		for index, endpoint := range service.Endpoints {
			if endpoint.Protocol != EndpointProtocolHTTP {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: web service %q can only declare http endpoints", serviceName))
			}
			if endpoint.Service != "" && endpoint.Service != serviceName {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: endpoint %q references unknown service %q", endpoint.Name, endpoint.Service))
			}
			publicPaths, err := NormalizePublicPaths(endpoint.PublicPaths)
			if err != nil {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: endpoint %q public_paths: %w", endpoint.Name, err))
			}
			service.Endpoints[index].PublicPaths = publicPaths
			count++
		}
		services[serviceName] = service
	}
	if count != 1 {
		return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: web application requires exactly one http endpoint"))
	}
	return withGateRule("MPK-MANIFEST-ENDPOINT", validateServiceEndpoints(flattenEndpoints(services), true))
}

func validateServiceManifestEndpoints(services map[string]ManifestService) error {
	endpoints := flattenEndpoints(services)
	if len(endpoints) == 0 {
		return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: service application requires at least one endpoint"))
	}
	for serviceName, declaration := range services {
		for _, endpoint := range declaration.Endpoints {
			if len(endpoint.PublicPaths) > 0 {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: endpoint %q public_paths is only supported by a web http endpoint", endpoint.Name))
			}
			if endpoint.Standalone {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: endpoint %q standalone is only supported by a web http endpoint", endpoint.Name))
			}
			if endpoint.Service != "" && endpoint.Service != serviceName {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: endpoint %q must belong to its declaring service %q", endpoint.Name, serviceName))
			}
			if endpoint.Protocol != EndpointProtocolTCP && endpoint.Protocol != EndpointProtocolUDP {
				return withGateRule("MPK-MANIFEST-ENDPOINT", fmt.Errorf("manifest: service endpoint %q must use tcp or udp", endpoint.Name))
			}
		}
	}
	return withGateRule("MPK-MANIFEST-ENDPOINT", validateServiceEndpoints(endpoints, false))
}

// NormalizePublicPaths 校验公开路径声明并返回按字典序排列的独立副本。
// 调用方必须保存返回值，不能依赖 manifest 中的声明顺序产生运行时语义。
func NormalizePublicPaths(publicPaths []string) ([]string, error) {
	if len(publicPaths) == 0 {
		return nil, nil
	}
	if len(publicPaths) > 32 {
		return nil, fmt.Errorf("must contain at most 32 paths")
	}
	normalized := slices.Clone(publicPaths)
	for _, publicPath := range normalized {
		if err := validatePublicPath(publicPath); err != nil {
			return nil, fmt.Errorf("path %q %w", publicPath, err)
		}
	}
	slices.Sort(normalized)
	for index, publicPath := range normalized {
		if index == 0 {
			continue
		}
		parent := normalized[index-1]
		if publicPath == parent {
			return nil, fmt.Errorf("contains duplicate path %q", publicPath)
		}
		if parent == "/" || strings.HasPrefix(publicPath, parent+"/") {
			return nil, fmt.Errorf("path %q is covered by %q", publicPath, parent)
		}
	}
	return normalized, nil
}

func validatePublicPath(publicPath string) error {
	if len(publicPath) == 0 || publicPath[0] != '/' {
		return fmt.Errorf("must start with /")
	}
	if len(publicPath) > 256 {
		return fmt.Errorf("must be at most 256 bytes")
	}
	if publicPath != "/" && strings.HasSuffix(publicPath, "/") {
		return fmt.Errorf("must not end with /")
	}
	if strings.ContainsAny(publicPath, "?#") {
		return fmt.Errorf("must not contain a query or fragment")
	}
	if strings.Contains(publicPath, `\`) {
		return fmt.Errorf("must not contain a backslash")
	}
	if strings.Contains(publicPath, "%") {
		return fmt.Errorf("must not contain percent-encoding")
	}
	if strings.IndexFunc(publicPath, unicode.IsControl) >= 0 {
		return fmt.Errorf("must not contain a control character")
	}
	if path.Clean(publicPath) != publicPath {
		return fmt.Errorf("must be canonical without empty, current or parent segments")
	}
	return nil
}

// MatchesPublicPath 按完整路径段判断应用内路径是否命中公开声明。
// publicPaths 必须先经 NormalizePublicPaths 校验；query、方法和传输形态不属于该接口。
func MatchesPublicPath(publicPaths []string, applicationPath string) bool {
	for _, publicPath := range publicPaths {
		if publicPath == "/" || applicationPath == publicPath || strings.HasPrefix(applicationPath, publicPath+"/") {
			return true
		}
	}
	return false
}

func flattenEndpoints(services map[string]ManifestService) []ServiceEndpoint {
	result := make([]ServiceEndpoint, 0)
	for serviceName, service := range services {
		for _, endpoint := range service.Endpoints {
			if endpoint.Service == "" {
				endpoint.Service = serviceName
			}
			result = append(result, endpoint)
		}
	}
	return result
}

func validateManifestSettings(settings []Setting) error {
	seen := make(map[string]struct{}, len(settings))
	for _, setting := range settings {
		if setting.Key == "" || setting.Label == "" || setting.Type == "" {
			return fmt.Errorf("manifest: setting key, label and type are required")
		}
		switch setting.Type {
		case "string", "number", "bool", "secret", "select":
		default:
			return fmt.Errorf("manifest: setting %q has unsupported type %q", setting.Key, setting.Type)
		}
		if _, exists := seen[setting.Key]; exists {
			return fmt.Errorf("manifest: duplicate setting key %q", setting.Key)
		}
		seen[setting.Key] = struct{}{}
		// default 是应用可直接安装的运行值。YAML 解析会记录显式空值；
		// 旧的内存构造值仍以非空 Default 视为已提供，避免破坏内部快照读取。
		if !setting.DefaultSet && setting.Default == "" {
			return fmt.Errorf("manifest: setting %q must declare a default", setting.Key)
		}
		if setting.Required && setting.Type != "secret" && setting.Default == "" {
			return fmt.Errorf("manifest: setting %q is required and must have a non-empty default", setting.Key)
		}
		if setting.Type == "select" && len(setting.Options) == 0 {
			return fmt.Errorf("manifest: select setting %q requires options", setting.Key)
		}
		if setting.Type != "select" && len(setting.Options) != 0 {
			return fmt.Errorf("manifest: setting %q options are only valid for select", setting.Key)
		}
		switch setting.Type {
		case "number":
			if _, err := strconv.ParseFloat(setting.Default, 64); err != nil {
				return fmt.Errorf("manifest: setting %q default is not a number", setting.Key)
			}
		case "bool":
			if setting.Default != "true" && setting.Default != "false" {
				return fmt.Errorf("manifest: setting %q default is not a boolean", setting.Key)
			}
		case "select":
			if !slices.Contains(setting.Options, setting.Default) {
				return fmt.Errorf("manifest: setting %q default is not in options", setting.Key)
			}
		}
	}
	return nil
}

func validateServiceEnvironment(services map[string]ManifestService, settings []Setting) error {
	known := make(map[string]struct{}, len(settings))
	used := make(map[string]struct{}, len(settings))
	for _, setting := range settings {
		known[setting.Key] = struct{}{}
	}
	for serviceName, service := range services {
		if err := validateServiceLifecycle(serviceName, service.Lifecycle); err != nil {
			return err
		}
		for name, source := range service.Environment {
			if name == "" || strings.HasPrefix(name, "METIS_") {
				return fmt.Errorf("manifest: service %q has invalid environment name %q", serviceName, name)
			}
			if (source.Value == nil) == (source.Setting == nil) {
				return fmt.Errorf("manifest: service %q environment %q requires exactly one value or setting", serviceName, name)
			}
			if source.Setting != nil {
				if _, exists := known[*source.Setting]; !exists {
					return fmt.Errorf("manifest: service %q environment %q references unknown setting %q", serviceName, name, *source.Setting)
				}
				used[*source.Setting] = struct{}{}
			}
			for _, match := range manifestPlaceholderPattern.FindAllStringSubmatch(stringValue(source.Value), -1) {
				if err := validateServicePlaceholder(serviceName, service, match[1], modelsForService(service)); err != nil {
					return err
				}
			}
		}
		seenTargets := make(map[string]struct{}, len(service.Mounts))
		for _, mount := range service.Mounts {
			if mount.Target == "" || !strings.HasPrefix(mount.Target, "/") || mount.Target == "/" {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q mount target must be an absolute non-root path", serviceName))
			}
			target := path.Clean(mount.Target)
			if isReservedMountTarget(target) {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q mount target %q is reserved", serviceName, mount.Target))
			}
			if _, exists := seenTargets[target]; exists {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q has duplicate mount target %q", serviceName, mount.Target))
			}
			seenTargets[target] = struct{}{}
			if !isManagedMountSource(mount.Source) {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q has invalid mount source %q", serviceName, mount.Source))
			}
			if !isCanonicalManagedSubpath(mount.Subpath) {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q has invalid mount subpath %q", serviceName, mount.Subpath))
			}
			if mount.Source == "overlay" && !mount.ReadOnly {
				return withGateRule("MPK-MANIFEST-MOUNT", fmt.Errorf("manifest: service %q overlay mount must be read-only", serviceName))
			}
		}
	}
	for setting := range known {
		if _, exists := used[setting]; !exists {
			return fmt.Errorf("manifest: setting %q is declared but not used by any service environment", setting)
		}
	}
	return nil
}

func validateServiceLifecycle(serviceName string, lifecycle ServiceLifecycle) error {
	if lifecycle.Oneshot {
		if lifecycle.Restart != "" && lifecycle.Restart != "no" {
			return withGateRule("MPK-MANIFEST-LIFECYCLE", fmt.Errorf("manifest: service %q oneshot lifecycle must omit restart or use no", serviceName))
		}
		return nil
	}
	if lifecycle.Restart != "unless-stopped" {
		return withGateRule("MPK-MANIFEST-LIFECYCLE", fmt.Errorf("manifest: service %q must declare lifecycle.restart: unless-stopped", serviceName))
	}
	return nil
}

func isManagedMountSource(source string) bool {
	switch source {
	case "program", "config", "data", "log", "tmp", "overlay":
		return true
	default:
		return false
	}
}

// isCanonicalManagedSubpath 只接受 managed mount root 下的规范化相对路径。
func isCanonicalManagedSubpath(subpath string) bool {
	if subpath == "" || path.IsAbs(subpath) || strings.ContainsRune(subpath, '\x00') || strings.Contains(subpath, "\\") {
		return subpath == ""
	}
	if path.Clean(subpath) != subpath || strings.HasPrefix(subpath, "../") || subpath == ".." ||
		strings.HasPrefix(subpath, "/") || strings.HasSuffix(subpath, "/") || strings.Contains(subpath, "//") {
		return false
	}
	for _, part := range strings.Split(subpath, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func managedMountPath(mount Mount) string {
	if mount.Subpath == "" {
		return mount.Source
	}
	return mount.Source + "/" + mount.Subpath
}

func isReservedMountTarget(target string) bool {
	for _, root := range []string{"/proc", "/sys", "/dev"} {
		if target == root || strings.HasPrefix(target, root+"/") {
			return true
		}
	}
	return target == "/var/run/docker.sock"
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func modelsForService(service ManifestService) map[string]struct{} {
	result := make(map[string]struct{})
	if request, exists := service.Capabilities["model-gateway"]; exists {
		for _, slot := range request.Slots {
			result[slot] = struct{}{}
		}
	}
	return result
}

func validateServicePlaceholder(serviceName string, service ManifestService, name string, slots map[string]struct{}) error {
	switch {
	case strings.HasPrefix(name, "METIS_DIR_"):
		return fmt.Errorf("manifest: service %q uses removed directory placeholder %q", serviceName, name)
	case strings.HasPrefix(name, "METIS_S3_"):
		if _, exists := service.Capabilities["object-storage"]; !exists {
			return fmt.Errorf("manifest: service %q uses %s without object-storage capability", serviceName, name)
		}
	case IsModelPlaceholder(name):
		parts := strings.Split(strings.TrimPrefix(name, "METIS_"), "_")
		if len(parts) < 3 {
			return fmt.Errorf("manifest: service %q uses invalid model placeholder %q", serviceName, name)
		}
		slot := strings.ToLower(parts[0]) + "." + parts[1]
		if _, exists := slots[slot]; !exists {
			return fmt.Errorf("manifest: service %q uses %s without model-gateway slot %s", serviceName, name, slot)
		}
	}
	return nil
}

func validateServiceCapabilities(services map[string]ManifestService, models map[string]ModelSlot, settings []Setting) ([]string, error) {
	usedSlots := make(map[string]struct{}, len(models))
	for slot, declaration := range models {
		if !modelSlotPattern.MatchString(slot) {
			return nil, fmt.Errorf("manifest: invalid model slot %q", slot)
		}
		if strings.TrimSpace(declaration.Interface) == "" {
			return nil, fmt.Errorf("manifest: model slot %q interface is required", slot)
		}
		parts := strings.SplitN(slot, ".", 2)
		modelType := parts[0]
		if _, allowed := ModelInterfaces[modelType][declaration.Interface]; !allowed {
			return nil, fmt.Errorf("manifest: model slot %q does not support interface %q", slot, declaration.Interface)
		}
		if len(declaration.Traits) > 0 {
			if modelType != "llm" {
				return nil, fmt.Errorf("manifest: model slot %q does not support traits", slot)
			}
			seenTrait := make(map[string]struct{}, len(declaration.Traits))
			for _, trait := range declaration.Traits {
				if _, allowed := ModelTraits[trait]; !allowed {
					return nil, fmt.Errorf("manifest: model slot %q has unsupported trait %q", slot, trait)
				}
				if _, dup := seenTrait[trait]; dup {
					return nil, fmt.Errorf("manifest: model slot %q has duplicate trait %q", slot, trait)
				}
				seenTrait[trait] = struct{}{}
			}
		}
		if declaration.Dimensions != 0 {
			if modelType != "embedding" {
				return nil, fmt.Errorf("manifest: model slot %q does not support dimensions", slot)
			}
			if declaration.Dimensions <= 0 {
				return nil, fmt.Errorf("manifest: model slot %q dimensions must be greater than 0", slot)
			}
		}
	}
	seen := make(map[string]struct{})
	for serviceName, service := range services {
		for capability, request := range service.Capabilities {
			if _, supported := Capabilities[capability]; !supported {
				return nil, fmt.Errorf("manifest: service %q requests unsupported capability %q", serviceName, capability)
			}
			if capability != "model-gateway" && len(request.Slots) != 0 {
				return nil, fmt.Errorf("manifest: capability %q on service %q cannot declare model slots", capability, serviceName)
			}
			if capability != "runtime-config" && (len(request.Settings) != 0 || len(request.Events) != 0) {
				return nil, fmt.Errorf("manifest: capability %q on service %q cannot declare runtime config fields", capability, serviceName)
			}
			if capability == "runtime-config" {
				seenSettings := make(map[string]struct{}, len(request.Settings))
				for _, setting := range request.Settings {
					setting = strings.TrimSpace(setting)
					if setting == "" {
						return nil, fmt.Errorf("manifest: service %q runtime-config settings cannot contain an empty key", serviceName)
					}
					if _, duplicate := seenSettings[setting]; duplicate {
						return nil, fmt.Errorf("manifest: service %q runtime-config setting %q is duplicated", serviceName, setting)
					}
					if _, declared := settingByKey(settings, setting); !declared {
						return nil, fmt.Errorf("manifest: service %q runtime-config references undeclared setting %q", serviceName, setting)
					}
					seenSettings[setting] = struct{}{}
				}
				for event, argv := range request.Events {
					if _, allowed := RuntimeConfigEvents[event]; !allowed {
						return nil, fmt.Errorf("manifest: service %q runtime-config event %q is unsupported", serviceName, event)
					}
					if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" || !strings.HasPrefix(argv[0], "/") {
						return nil, fmt.Errorf("manifest: service %q runtime-config event %q must start with an absolute executable path", serviceName, event)
					}
					for index, argument := range argv {
						if strings.TrimSpace(argument) == "" {
							return nil, fmt.Errorf("manifest: service %q runtime-config event %q argument %d is empty", serviceName, event, index)
						}
					}
				}
			}
			if capability == "model-gateway" && len(request.Slots) == 0 {
				return nil, fmt.Errorf("manifest: service %q model-gateway capability requires at least one slot", serviceName)
			}
			for _, slot := range request.Slots {
				if _, exists := models[slot]; !exists {
					return nil, fmt.Errorf("manifest: service %q references undeclared model slot %q", serviceName, slot)
				}
				usedSlots[slot] = struct{}{}
			}
			seen[capability] = struct{}{}
		}
	}
	for slot := range models {
		if _, exists := usedSlots[slot]; !exists {
			return nil, fmt.Errorf("manifest: model slot %q is declared but not used by any service", slot)
		}
	}
	result := make([]string, 0, len(seen))
	for capability := range seen {
		result = append(result, capability)
	}
	slices.Sort(result)
	return result, nil
}

func settingByKey(settings []Setting, key string) (Setting, bool) {
	for _, setting := range settings {
		if setting.Key == key {
			return setting, true
		}
	}
	return Setting{}, false
}

// validateServiceEndpoints 校验 endpoint 的最小运行不变量；Compose 引用在读取架构文件后校验。
func validateServiceEndpoints(endpoints []ServiceEndpoint, allowHTTP bool) error {
	names := make(map[string]struct{}, len(endpoints))
	normalizedNames := make(map[string]string, len(endpoints))
	for index, endpoint := range endpoints {
		if endpoint.Name == "" || endpoint.Service == "" {
			return fmt.Errorf("manifest: endpoints[%d] requires name and service", index)
		}
		if !endpointNamePattern.MatchString(endpoint.Name) {
			return fmt.Errorf("manifest: endpoint name %q must start with a lowercase letter and contain only lowercase letters, digits, hyphens or underscores", endpoint.Name)
		}
		if endpoint.Protocol != EndpointProtocolTCP && endpoint.Protocol != EndpointProtocolUDP && (!allowHTTP || endpoint.Protocol != EndpointProtocolHTTP) {
			return fmt.Errorf("manifest: endpoint %q has unsupported protocol %q", endpoint.Name, endpoint.Protocol)
		}
		if endpoint.ContainerPort < 1 || endpoint.ContainerPort > 65535 {
			return fmt.Errorf("manifest: endpoint %q container_port must be between 1 and 65535", endpoint.Name)
		}
		if _, exists := names[endpoint.Name]; exists {
			return fmt.Errorf("manifest: duplicate endpoint name %q", endpoint.Name)
		}
		names[endpoint.Name] = struct{}{}
		normalized := strings.ToUpper(strings.ReplaceAll(endpoint.Name, "-", "_"))
		if previous, exists := normalizedNames[normalized]; exists {
			return fmt.Errorf("manifest: endpoint names %q and %q share normalized endpoint name %q", previous, endpoint.Name, normalized)
		}
		normalizedNames[normalized] = endpoint.Name
	}
	return nil
}
