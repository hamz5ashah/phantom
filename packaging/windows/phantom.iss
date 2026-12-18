; Phantom Windows installer (Inno Setup 6).
; Build:  ISCC.exe /DAppVersion=0.2.0 packaging\windows\phantom.iss
; Expects the staged dist\windows-amd64 folder.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif

#define AppName "Phantom"
#define AppPublisher "Syed Hamza Ali Shah"
#define AppContact "syedhamzaalishah31324@gmail.com"

[Setup]
AppId={{6F1D8C52-3B7A-4E0D-9C41-2A5B7E9D1F36}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppSupportURL=mailto:{#AppContact}
AppContact={#AppContact}
AppCopyright=Copyright (c) 2026 {#AppPublisher}. All Rights Reserved.
VersionInfoVersion={#AppVersion}.0
VersionInfoCompany={#AppPublisher}
VersionInfoDescription={#AppName} Setup
VersionInfoCopyright=Copyright (c) 2026 {#AppPublisher}. All Rights Reserved.
VersionInfoProductName={#AppName}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
LicenseFile=..\..\LICENSE
SetupIconFile=..\assets\phantom.ico
UninstallDisplayIcon={app}\phantom.ico
UninstallDisplayName={#AppName}
OutputDir=..\..\dist
OutputBaseFilename=Phantom-Setup-{#AppVersion}
Compression=lzma2/fast
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; Installs just for you without admin rights by default; the dialog offers "all users".
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ChangesEnvironment=yes
CloseApplications=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Shortcuts:"
Name: "addtopath"; Description: "Add Phantom to PATH, so the ""phantom"" command works in a terminal"; GroupDescription: "Command line:"

[InstallDelete]
; An older copy here would still be discovered on a CPU-only retry.
Type: files; Name: "{app}\runtime\ggml-vulkan.dll"

[Files]
Source: "..\..\dist\windows-amd64\runtime\*"; DestDir: "{app}\runtime"; Flags: ignoreversion recursesubdirs
Source: "..\..\dist\windows-amd64\starter\*"; DestDir: "{app}\starter"; Flags: ignoreversion recursesubdirs nocompression
Source: "..\..\dist\windows-amd64\phantom.exe"; DestDir: "{app}"; DestName: "phantom.exe"; Flags: ignoreversion
Source: "..\..\dist\windows-amd64\phantom-desktop.exe"; DestDir: "{app}"; DestName: "phantom-desktop.exe"; Flags: ignoreversion
Source: "..\assets\phantom.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "..\..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\phantom-desktop.exe"; IconFilename: "{app}\phantom.ico"
Name: "{group}\Uninstall {#AppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\phantom-desktop.exe"; IconFilename: "{app}\phantom.ico"; Tasks: desktopicon

[Registry]
; Per-user install: HKCU\Environment. All-users install: the system Path.
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; \
  Tasks: addtopath; Check: (not IsAdminInstallMode) and NeedsAddPath('HKCU', 'Environment')
Root: HKLM; Subkey: "SYSTEM\CurrentControlSet\Control\Session Manager\Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; \
  Tasks: addtopath; Check: IsAdminInstallMode and NeedsAddPath('HKLM', 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment')

[Run]
Filename: "{app}\phantom-desktop.exe"; Description: "Launch {#AppName}"; Flags: postinstall nowait runasoriginaluser skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM phantom-desktop.exe"; Flags: runhidden; RunOnceId: "StopPhantomDesktop"
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM phantom.exe"; Flags: runhidden; RunOnceId: "StopPhantom"

[Code]
function RootKey(Name: string): Integer;
begin
  if Name = 'HKLM' then Result := HKEY_LOCAL_MACHINE else Result := HKEY_CURRENT_USER;
end;

function NeedsAddPath(Root, SubKey: string): Boolean;
var
  Paths: string;
begin
  if not RegQueryStringValue(RootKey(Root), SubKey, 'Path', Paths) then
  begin
    Result := True;
    Exit;
  end;
  Result := Pos(';' + Uppercase(ExpandConstant('{app}')) + ';', ';' + Uppercase(Paths) + ';') = 0;
end;

procedure RemoveFromPath(Root, SubKey: string);
var
  Paths, App: string;
  P: Integer;
begin
  if not RegQueryStringValue(RootKey(Root), SubKey, 'Path', Paths) then Exit;
  App := ExpandConstant('{app}');
  P := Pos(';' + Uppercase(App) + ';', Uppercase(Paths) + ';');
  if P = 0 then Exit;
  Delete(Paths, P, Length(App) + 1);
  RegWriteExpandStringValue(RootKey(Root), SubKey, 'Path', Paths);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
  begin
    RemoveFromPath('HKCU', 'Environment');
    RemoveFromPath('HKLM', 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment');
  end;
end;
