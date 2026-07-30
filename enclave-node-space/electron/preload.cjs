// Exposes a minimal, typed control surface to the renderer. The React app uses
// window.enclave to drive the node process, window chrome, and autostart.

const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("enclave", {
  isDesktop: true,

  appInfo: () => ipcRenderer.invoke("app:info"),

  node: {
    status: () => ipcRenderer.invoke("node:status"),
    start: () => ipcRenderer.invoke("node:start"),
    stop: () => ipcRenderer.invoke("node:stop"),
    restart: () => ipcRenderer.invoke("node:restart"),
    logTail: () => ipcRenderer.invoke("node:logtail"),
    onState: (cb) => {
      const h = (_e, s) => cb(s);
      ipcRenderer.on("node:state", h);
      return () => ipcRenderer.removeListener("node:state", h);
    },
    onLog: (cb) => {
      const h = (_e, line) => cb(line);
      ipcRenderer.on("node:log", h);
      return () => ipcRenderer.removeListener("node:log", h);
    },
  },

  config: {
    get: () => ipcRenderer.invoke("config:get"),
    set: (cfg) => ipcRenderer.invoke("config:set", cfg),
  },

  settings: {
    get: () => ipcRenderer.invoke("appsettings:get"),
    set: (s) => ipcRenderer.invoke("appsettings:set", s),
  },

  autostart: {
    get: () => ipcRenderer.invoke("autostart:get"),
    set: (v) => ipcRenderer.invoke("autostart:set", v),
  },

  window: {
    minimize: () => ipcRenderer.invoke("window:minimize"),
    toggleMaximize: () => ipcRenderer.invoke("window:toggleMaximize"),
    close: () => ipcRenderer.invoke("window:close"),
    isMaximized: () => ipcRenderer.invoke("window:isMaximized"),
    onMaximized: (cb) => {
      const h = (_e, v) => cb(v);
      ipcRenderer.on("window:maximized", h);
      return () => ipcRenderer.removeListener("window:maximized", h);
    },
  },
});
