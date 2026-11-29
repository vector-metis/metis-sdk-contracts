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
