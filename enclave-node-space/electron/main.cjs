// Enclave Node Space - Electron main process.
//
// Wraps the React control surface in a frameless Windows desktop app and manages
// the bundled office-space-node.exe as a child process so the user can start,
// stop, and restart the relay straight from the UI. Config and workflow data
// live under %APPDATA%/EnclaveNodeSpace so they persist across sessions.

const { app, BrowserWindow, ipcMain, shell, nativeImage } = require("electron");
const path = require("path");
const fs = require("fs");
const { spawn } = require("child_process");

const isDev = !app.isPackaged;
const DEV_URL = process.env.ENCLAVE_DEV_URL || "http://localhost:5990";

// Use one stable app name so config + workflow data land in the same
// %APPDATA%\Enclave Node Space folder in both dev and packaged builds, and so
// they persist permanently across sessions.
app.setName("Enclave Node Space");

// Single instance: focus the existing window instead of opening a second one.
if (!app.requestSingleInstanceLock()) {
  app.quit();
  process.exit(0);
}

const userDataDir = app.getPath("userData");
const configPath = path.join(userDataDir, "config.json");
const appSettingsPath = path.join(userDataDir, "app-settings.json");

function nodeBinaryPath() {
  const name = "office-space-node.exe";
  return isDev
    ? path.join(__dirname, "resources", name)
    : path.join(process.resourcesPath, name);
}

// ---- config.json (shared with the node) ------------------------------------

function readJSON(file, fallback) {
  try {
    return JSON.parse(fs.readFileSync(file, "utf8"));
  } catch {
    return fallback;
  }
}

function writeJSON(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(data, null, 2));
}

function getConfig() {
  return readJSON(configPath, {
    orgKey: "",
    adminKey: "",
    mode: "primary",
    primaryUrl: "",
    host: "",
    port: 47825,
    mgmtPort: 47826,
    apiUrl: "https://zashiron.org",
    licenseFile: "",
    nodeIdFile: "",
  });
}

function getAppSettings() {
  return readJSON(appSettingsPath, { autoStartNode: true });
}

// ---- node process supervisor -----------------------------------------------

let nodeProc = null;
let nodeState = {
  running: false,
  pid: null,
  exitCode: null,
  startedAt: null,
  error: null,
};

// Ring buffer of raw process output so the renderer can show why the node
// failed to start even if it exits before the HTTP API (and its log stream)
// ever comes up.
const nodeLogBuffer = [];
function pushLog(text) {
  for (const line of String(text).split(/\r?\n/)) {
    if (!line) continue;
    nodeLogBuffer.push(line);
  }
  while (nodeLogBuffer.length > 600) nodeLogBuffer.shift();
  for (const w of BrowserWindow.getAllWindows()) {
    w.webContents.send("node:log", text);
  }
}

function pushState() {
  for (const w of BrowserWindow.getAllWindows()) {
    w.webContents.send("node:state", nodeState);
  }
}

function startNode() {
  if (nodeProc) return nodeState;
  const bin = nodeBinaryPath();
  if (!fs.existsSync(bin)) {
    nodeState = { ...nodeState, running: false, error: "node binary not found: " + bin };
    pushState();
    return nodeState;
  }
  // --disable-update: the node bundled inside Enclave Node Space must never
  // self-update. Its version is managed by the app, so the heartbeat's
  // self-update path (which re-execs the binary and orphans it from this
  // supervisor) is turned off.
  const args = ["--config-file", configPath, "--disable-update"];
  nodeProc = spawn(bin, args, {
    cwd: userDataDir,
    env: { ...process.env, OFFICE_SPACE_DISABLE_UPDATE: "1" },
    windowsHide: true,
  });
  nodeState = {
    running: true,
    pid: nodeProc.pid,
    exitCode: null,
    startedAt: Date.now(),
    error: null,
  };
  pushState();

  const relayLog = (buf) => pushLog(buf.toString());
  nodeProc.stdout.on("data", relayLog);
  nodeProc.stderr.on("data", relayLog);

  nodeProc.on("exit", (code) => {
    nodeState = {
      running: false,
      pid: null,
      exitCode: code,
      startedAt: nodeState.startedAt,
      error: code && code !== 0 ? `node exited with code ${code}` : null,
    };
    nodeProc = null;
    pushState();
  });
  return nodeState;
}

function stopNode() {
  return new Promise((resolve) => {
    if (!nodeProc) {
      resolve(nodeState);
      return;
    }
    const proc = nodeProc;
    const done = () => resolve(nodeState);
    proc.once("exit", done);
    // Graceful first, then force after a grace period.
    try {
      proc.kill();
    } catch {
      /* already gone */
    }
    setTimeout(() => {
      if (nodeProc === proc) {
        try {
          proc.kill("SIGKILL");
        } catch {
          /* ignore */
        }
      }
    }, 4000);
  });
}

async function restartNode() {
  await stopNode();
  await new Promise((r) => setTimeout(r, 500));
  return startNode();
}

// ---- window ----------------------------------------------------------------

let mainWindow = null;

function createWindow() {
  const iconPath = path.join(__dirname, "resources", "icon.png");
  mainWindow = new BrowserWindow({
    width: 1200,
    height: 800,
    minWidth: 940,
    minHeight: 640,
    frame: false,
    show: false,
    backgroundColor: "#000000",
    title: "Enclave Node Space",
    icon: fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : undefined,
    webPreferences: {
      preload: path.join(__dirname, "preload.cjs"),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });

  if (isDev) {
    mainWindow.loadURL(DEV_URL);
  } else {
    mainWindow.loadFile(path.join(__dirname, "..", "dist", "index.html"));
  }

  mainWindow.once("ready-to-show", () => mainWindow.show());

  const emitMax = () =>
    mainWindow.webContents.send("window:maximized", mainWindow.isMaximized());
  mainWindow.on("maximize", emitMax);
  mainWindow.on("unmaximize", emitMax);

  // Open external links in the system browser, never in-app.
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url);
    return { action: "deny" };
  });
}

// ---- IPC -------------------------------------------------------------------

function registerIpc() {
  ipcMain.handle("app:info", () => {
    const cfg = getConfig();
    const mgmtPort = cfg.mgmtPort || 47826;
    return {
      platform: process.platform,
      version: app.getVersion(),
      mgmtPort,
      apiBase: `http://127.0.0.1:${mgmtPort}/api`,
      userDataDir,
    };
  });

  ipcMain.handle("node:status", () => nodeState);
  ipcMain.handle("node:start", () => startNode());
  ipcMain.handle("node:stop", () => stopNode());
  ipcMain.handle("node:restart", () => restartNode());
  ipcMain.handle("node:logtail", () => nodeLogBuffer.slice());

  ipcMain.handle("config:get", () => getConfig());
  ipcMain.handle("config:set", (_e, cfg) => {
    writeJSON(configPath, cfg);
    return getConfig();
  });

  ipcMain.handle("appsettings:get", () => getAppSettings());
  ipcMain.handle("appsettings:set", (_e, s) => {
    writeJSON(appSettingsPath, s);
    return getAppSettings();
  });

  ipcMain.handle("autostart:get", () =>
    app.getLoginItemSettings().openAtLogin,
  );
  ipcMain.handle("autostart:set", (_e, enabled) => {
    app.setLoginItemSettings({
      openAtLogin: !!enabled,
      path: process.execPath,
      args: [],
    });
    return app.getLoginItemSettings().openAtLogin;
  });

  ipcMain.handle("window:minimize", () => mainWindow?.minimize());
  ipcMain.handle("window:toggleMaximize", () => {
    if (!mainWindow) return false;
    if (mainWindow.isMaximized()) mainWindow.unmaximize();
    else mainWindow.maximize();
    return mainWindow.isMaximized();
  });
  ipcMain.handle("window:close", () => mainWindow?.close());
  ipcMain.handle("window:isMaximized", () => !!mainWindow?.isMaximized());
}

// ---- lifecycle -------------------------------------------------------------

app.on("second-instance", () => {
  if (mainWindow) {
    if (mainWindow.isMinimized()) mainWindow.restore();
    mainWindow.focus();
  }
});

app.whenReady().then(() => {
  registerIpc();
  createWindow();

  // Auto-start the relay if the user opted in.
  if (getAppSettings().autoStartNode) {
    startNode();
  }

  app.on("activate", () => {
    if (BrowserWindow.getAllWindows().length === 0) createWindow();
  });
});

app.on("window-all-closed", async () => {
  await stopNode();
  if (process.platform !== "darwin") app.quit();
});

app.on("before-quit", async (e) => {
  if (nodeProc) {
    e.preventDefault();
    await stopNode();
    app.exit(0);
  }
});
