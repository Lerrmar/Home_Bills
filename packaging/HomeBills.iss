#ifndef AppVersion
  #error AppVersion must be passed by release.ps1
#endif
[Setup]
AppId={{BAE3F8C0-1535-46A6-9BF3-276868CB0950}
AppName=Home Bills
AppVersion={#AppVersion}
AppPublisher=Lerrmar
AppPublisherURL=https://github.com/Lerrmar/Home_Bills
DefaultDirName={localappdata}\Programs\HomeBills
DefaultGroupName=Home Bills
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
AppMutex=Local\HomeBills.Database.8
CloseApplications=no
RestartApplications=no
SetupIconFile=HomeBills.ico
WizardImageFile=wizard.bmp
WizardStyle=modern
UninstallDisplayIcon={app}\HomeBills.exe
OutputDir=..\build\release
OutputBaseFilename=HomeBills-{#AppVersion}-setup-win64
Compression=lzma2
SolidCompression=yes
DisableProgramGroupPage=yes
VersionInfoVersion={#AppVersion}
[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"
[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked
[Files]
Source: "..\build\bin\HomeBills.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\build\release-stage\licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion recursesubdirs createallsubdirs
[Icons]
Name: "{autoprograms}\Home Bills"; Filename: "{app}\HomeBills.exe"
Name: "{autodesktop}\Home Bills"; Filename: "{app}\HomeBills.exe"; Tasks: desktopicon
[Run]
Filename: "{app}\HomeBills.exe"; Description: "{cm:LaunchProgram,Home Bills}"; Flags: nowait postinstall skipifsilent
[Code]
const RuntimeKey = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
function RuntimeAt(Root: Integer): Boolean;
var V: String;
begin
  Result := RegQueryStringValue(Root, RuntimeKey, 'pv', V) and (V <> '') and (V <> '0.0.0.0');
end;
function InitializeSetup(): Boolean;
begin
  Result := RuntimeAt(HKLM32) or RuntimeAt(HKCU32) or RuntimeAt(HKCU64);
  if not Result then
    MsgBox('Microsoft Edge WebView2 Runtime is required. Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and run Setup again.', mbError, MB_OK);
end;
function PrepareToInstall(var NeedsRestart: Boolean): String;
var Target, DataDir: String;
begin
  Target := AddBackslash(ExpandFileName(ExpandConstant('{app}')));
  DataDir := AddBackslash(ExpandFileName(ExpandConstant('{localappdata}\HomeBills')));
  Result := '';
  if (CompareText(Copy(Target, 1, Length(DataDir)), DataDir) = 0) or
     (CompareText(Copy(DataDir, 1, Length(Target)), Target) = 0) then
    Result := 'Choose a program directory separate from the Home Bills data directory.';
end;
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var V: String;
begin
  { Only remove an autostart value pointing at this installed executable. Never remove the data directory. }
  if CurUninstallStep = usUninstall then
    if RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'HomeBills.Local', V) then
      if CompareText(V, '"' + ExpandConstant('{app}\HomeBills.exe') + '"') = 0 then
        RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'HomeBills.Local');
end;
