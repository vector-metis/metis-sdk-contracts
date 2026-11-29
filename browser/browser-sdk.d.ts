/** 当前应用的可信浏览器运行时上下文。 */
export interface MetisBrowserContext {
  appId: string;
  appType: "RUNTIME_APPLICATION_TYPE_WEB";
  version: string;
  tenantId: string;
  userId: string;
  role: string;
  actorType: "RUNTIME_ACTOR_TYPE_USER";
  /** 以下字段只在 Workspace 外壳内提供。 */
  locale?: string;
  theme?: string;
  viewport?: { width: number; height: number };
  route?: string;
}

/** source 应用声明的 Web 依赖。 */
export interface MetisWebDependency {
  appId: string;
  alias: string;
  required: boolean;
  requestedVersion: string;
  resolvedVersion: string;
  packageSha256: string;
  direct: boolean;
  resolutionError: string;
  appType: "RUNTIME_APPLICATION_TYPE_WEB";
  available: boolean;
  webBasePath: string;
}

/** 平台统一提示。message 为 1-500 字符。 */
export interface MetisToastOptions {
  level?: "success" | "info" | "warning" | "error";
  message: string;
}

/** 平台登录弹窗返回的签名身份令牌，由应用后端校验。 */
export interface MetisIdentityToken {
  token: string;
  expiresAt: string;
  nonce: string;
}

/* 应用权限与组织目录（ADR-0094）。浏览器端结果只用于界面显示，后端必须用后端 SDK 重新判断。 */
export type MetisPrincipalType = "user" | "org" | "group" | "tenant";
/** 选中的主体：user:N、org:N、org:N/*、group:N 或 tenant。 */
export interface MetisPickedPrincipal { principal: string; type: MetisPrincipalType; id: string; name: string; includeChildren?: boolean; }
/** 一条数据授权；expiresAt 是 RFC 3339 时间。 */
export interface MetisDataGrant { principal: string; level: string; except?: string[]; expiresAt?: string; }
export interface MetisDataScope { all: boolean; self: boolean; orgIds: string[]; allExceptOrgIds: string[]; }
export interface MetisAppAccess {
  userId: string; tenantId: string; permissions: string[];
  scopes: Record<string, MetisDataScope>; principals: string[]; revision: string;
}
export interface MetisDirectoryEntry { principal: string; type: string; id: string; name: string; description: string; }
export interface MetisPrincipalDescription { principal: string; valid: boolean; type?: string; id?: string; name?: string; includeChildren?: boolean; }

/** 宿主生命周期事件名。 */
export type MetisEventName = "context.changed" | "route.changed" | "sidebar.visibility.changed" | "platform.auth.required";

/** 平台注入到已安装 Web 应用中的浏览器能力。 */
export interface MetisBrowserSDK {
  appURL(path?: string): string;
  getContext(): Promise<MetisBrowserContext>;
  listDependencies(): Promise<MetisWebDependency[]>;
  dependency(aliasOrAppId: string): Promise<MetisWebDependency>;
  dependencyURL(aliasOrAppId: string, path?: string): Promise<string>;
  /** 以下能力需要 Workspace 外壳；独立打开时返回 CAPABILITY_UNAVAILABLE。 */
  openAppPage(options: { app: string; path?: string; query?: Record<string, string> }): Promise<void>;
  ui: {
    sidebar: { hide(): Promise<void>; show(): Promise<void> };
    toast: { show(options: MetisToastOptions): Promise<void> };
    /**
     * 打开平台选人弹窗，只返回数据，不保存。需要 manifest 声明 permissions.directory。
     * Workspace 内为覆盖层，应用独立打开时为弹出窗口（须在用户点击时调用，ADR-0095）。
     * 失败时 error.reason 为 CANCELLED、CAPABILITY_UNAVAILABLE、INVALID_ARGUMENT 或 POPUP_BLOCKED。
     */
    pickPrincipals(options?: { title?: string; description?: string; types?: MetisPrincipalType[]; multiple?: boolean; selected?: string[] }): Promise<MetisPickedPrincipal[]>;
    /** 打开数据授权编辑弹窗；levels 从低到高，maxLevel 是当前用户的委派上限。返回完整的新列表和显示名。 */
    editGrants(options: {
      title?: string; description?: string; levels: { key: string; name: string }[];
      grants?: MetisDataGrant[]; types?: MetisPrincipalType[]; maxLevel?: string;
    }): Promise<{ grants: MetisDataGrant[]; names: Record<string, string> }>;
    /** 在新标签页打开本应用的功能权限管理页；失败时 error.reason 为 POPUP_BLOCKED。 */
    openPermissionSettings(): Promise<void>;
    /**
     * 以同源弹出窗口打开本应用自己的页面（ADR-0095），返回该页面 popup.close 的结果。必须在用户点击时调用。
     * path 为应用内相对路径；data 与结果须可 JSON 序列化；width 320–1600、height 240–1200（默认 720 × 640）。
     * 失败时 error.reason 为 CANCELLED、POPUP_BLOCKED 或 INVALID_ARGUMENT。
     */
    openPopup<T = unknown>(options: { path: string; data?: unknown; width?: number; height?: number }): Promise<T>;
  };
  /** 供 openPopup 打开的页面使用：读取数据、返回结果或取消。 */
  popup: {
    isPopup(): boolean;
    data<T = unknown>(): Promise<T>;
    close(result?: unknown): Promise<void>;
    cancel(): Promise<void>;
  };
  /** 当前用户在本应用的权限。 */
  access(): Promise<MetisAppAccess>;
  /** 判断函数与后端 SDK 一致，由 fixtures/access.json 固定。 */
  can(access: MetisAppAccess, key: string): boolean;
  scope(access: MetisAppAccess, key: string): MetisDataScope;
  scopeAllows(scope: MetisDataScope, ownerUserId: string | null | undefined, ownerOrgId: string | null | undefined, userId: string): boolean;
  grantMatches(grant: MetisDataGrant, principals: string[], now?: string | number | Date): boolean;
  highestLevel(grants: MetisDataGrant[], principals: string[], levels: string[], now?: string | number | Date): string;
  /** 组织目录（需要目录访问，Workspace 内外均可用）。 */
  directory: {
    organizations(): Promise<{ id: string; parentId: string; name: string; leads: { userId: string; name: string }[] }[]>;
    search(q: string, types?: ("user" | "org" | "group")[]): Promise<MetisDirectoryEntry[]>;
    describe(principals: string[]): Promise<Record<string, MetisPrincipalDescription>>;
  };
  on(name: MetisEventName, callback: (value: unknown) => void): () => void;
  /** 平台登录，外壳内外都可用；必须在用户操作中调用。 */
  auth: {
    login(options?: { nonce?: string }): Promise<MetisIdentityToken>;
  };
}

declare global {
  interface Window {
    Metis: MetisBrowserSDK;
  }
}

export {};
