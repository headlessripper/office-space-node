// Access to the Electron bridge exposed by preload.cjs as window.enclave.
// When running in a browser (dev/web), this is undefined and the app falls back
// to pure HTTP control of the node.

import type { NodeConfigPayload } from "@/lib/node-api";

export interface NodeProcState {
  running: boolean;
  pid: number | null;
  exitCode: number | null;
  startedAt: number | null;
  error: string | null;
}

export interface AppInfo {
  platform: string;
  version: string;
  mgmtPort: number;
  apiBase: string;
  userDataDir: string;
}

export interface EnclaveBridge {
  isDesktop: true;
  appInfo: () => Promise<AppInfo>;
  node: {
    status: () => Promise<NodeProcState>;
    start: () => Promise<NodeProcState>;
    stop: () => Promise<NodeProcState>;
    restart: () => Promise<NodeProcState>;
    logTail: () => Promise<string[]>;
    onState: (cb: (s: NodeProcState) => void) => () => void;
    onLog: (cb: (line: string) => void) => () => void;
  };
  config: {
    get: () => Promise<NodeConfigPayload>;
    set: (cfg: NodeConfigPayload) => Promise<NodeConfigPayload>;
  };
  settings: {
    get: () => Promise<{ autoStartNode: boolean }>;
    set: (s: { autoStartNode: boolean }) => Promise<{ autoStartNode: boolean }>;
  };
  autostart: {
    get: () => Promise<boolean>;
    set: (v: boolean) => Promise<boolean>;
  };
  window: {
    minimize: () => Promise<void>;
    toggleMaximize: () => Promise<boolean>;
    close: () => Promise<void>;
    isMaximized: () => Promise<boolean>;
    onMaximized: (cb: (v: boolean) => void) => () => void;
  };
}

declare global {
  interface Window {
    enclave?: EnclaveBridge;
  }
}

export const desktop: EnclaveBridge | undefined =
  typeof window !== "undefined" ? window.enclave : undefined;

export const isDesktop = !!desktop;
