; Inno Setup script for Enclave Node Space (Windows).
;
; Bundles the electron-builder output (release\win-unpacked, which already
; contains the packaged Electron app plus the office-space-node.exe relay in
; resources\) into a single installer, with optional launch-on-login.
;
; Build order:
;   1. cd enclave-node-space
;   2. npm run build   (vite production build)
;   3. npx electron-builder --win dir -c.directories.output=dist-win
;   4. compile this script with Inno Setup 6 (ISCC.exe installer\enclave-node-space.iss)
;   5. ship dist-win\EnclaveNodeSpace-Setup-1.0.0.exe

#define AppName "Enclave Node Space"
#define AppVersion "1.0.0"
#define AppPublisher "Zashiron"
#define AppExe "Enclave Node Space.exe"

[Setup]
AppId={{6B4B2E2A-3C21-4E9E-9C0A-9F0A17C3D2E7}}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir=..\dist-win
OutputBaseFilename=EnclaveNodeSpace-Setup-{#AppVersion}
SetupIconFile=..\build\icon.ico
UninstallDisplayIcon={app}\{#AppExe}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesInstallIn64BitMode=x64compatible
; Per-user install: no UAC prompt, and the HKCU autostart key targets the real
; user. Ideal for the everyday "normal user" distribution.
PrivilegesRequired=lowest

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional icons:"
Name: "startuplogon"; Description: "Start Enclave Node Space automatically when I log in to Windows"; GroupDescription: "Startup:"

[Files]
Source: "..\dist-win\win-unpacked\*"; DestDir: "{app}"; Flags: recursesubdirs createallsubdirs ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{group}\Uninstall {#AppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Registry]
; Launch on logon (per-user Run key). Removed on uninstall.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; \
  ValueType: string; ValueName: "EnclaveNodeSpace"; ValueData: """{app}\{#AppExe}"""; \
  Flags: uninsdeletevalue; Tasks: startuplogon

[Run]
Filename: "{app}\{#AppExe}"; Description: "Launch {#AppName}"; Flags: nowait postinstall skipifsilent
