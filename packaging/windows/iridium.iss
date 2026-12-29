; Iridium's Windows installer. Build with scripts/windows-installer.ps1, which supplies AppExe,
; AppVersion, AppNumericVersion and AppArch and sets the output directory. Runtime remains the
; single Iridium binary.

#ifndef AppVersion
  #define AppVersion "dev"
#endif
#ifndef AppNumericVersion
  #define AppNumericVersion "0.0.0.0"
#endif
#ifndef AppArch
  #define AppArch "amd64"
#endif
#ifndef AppExe
  #error AppExe must name the built iridium.exe
#endif

#if AppArch == "arm64"
  #define ArchAllowed "arm64"
  #define ArchMode "arm64"
#else
  #define ArchAllowed "x64compatible"
  #define ArchMode "x64compatible"
#endif

[Setup]
; Keep this identifier stable: Windows uses it to recognize upgrades and the uninstaller.
AppId={{6D3D6F87-4E62-4C34-A2A2-6CF0C7D87E31}
AppName=Iridium
AppVersion={#AppVersion}
AppVerName=Iridium {#AppVersion}
AppPublisher=Iridium
AppPublisherURL=https://github.com/kumoSleeping/Iridium
AppSupportURL=https://github.com/kumoSleeping/Iridium/issues
AppUpdatesURL=https://github.com/kumoSleeping/Iridium/releases
VersionInfoVersion={#AppNumericVersion}
VersionInfoProductName=Iridium
DefaultDirName={autopf}\Iridium
DefaultGroupName=Iridium
DisableProgramGroupPage=yes
AllowNoIcons=yes
UsePreviousAppDir=yes
UsePreviousTasks=yes
PrivilegesRequired=lowest
ArchitecturesAllowed={#ArchAllowed}
ArchitecturesInstallIn64BitMode={#ArchMode}
OutputBaseFilename=Iridium-Setup-{#AppVersion}-{#AppArch}
SetupIconFile=Iridium.ico
UninstallDisplayIcon={app}\iridium.exe
UninstallDisplayName=Iridium
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ShowLanguageDialog=no
LanguageDetectionMethod=uilanguage
; Do not use Restart Manager: holders run the same iridium.exe and must not be terminated by an
; installer. The existing executable is renamed aside before writing the new one.
CloseApplications=no
RestartApplications=no
ChangesEnvironment=yes
MinVersion=10.0

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "chinesesimplified"; MessagesFile: "languages\ChineseSimplified.isl"
Name: "chinesetraditional"; MessagesFile: "languages\ChineseTraditional.isl"

[CustomMessages]
english.StartMenuIcon=Create a &Start Menu shortcut
chinesesimplified.StartMenuIcon=创建开始菜单快捷方式(&S)
chinesetraditional.StartMenuIcon=建立開始功能表圖示(&S)
english.UninstallIcon=Uninstall Iridium
chinesesimplified.UninstallIcon=卸载 Iridium
chinesetraditional.UninstallIcon=解除安裝 Iridium
english.UninstallPromptUser=Remove this user's Iridium settings, databases, credentials and caches?
chinesesimplified.UninstallPromptUser=是否同时删除此用户的 Iridium 设置、数据库、凭据和缓存？
chinesetraditional.UninstallPromptUser=是否同時刪除此使用者的 Iridium 設定、資料庫、認證資料與快取？
english.UninstallYes=Yes - remove Iridium data and caches
chinesesimplified.UninstallYes=是 - 删除 Iridium 数据与缓存
chinesetraditional.UninstallYes=是 - 刪除 Iridium 資料與快取
english.UninstallNo=No - keep user data for a future reinstall
chinesesimplified.UninstallNo=否 - 保留用户数据，便于以后重新安装
chinesetraditional.UninstallNo=否 - 保留使用者資料，以便日後重新安裝
english.UninstallCancel=Cancel - do not uninstall
chinesesimplified.UninstallCancel=取消 - 不卸载
chinesetraditional.UninstallCancel=取消 - 不要解除安裝
english.UninstallAgentNote=Agent transcripts (such as Claude Code and Codex) are never removed.
chinesesimplified.UninstallAgentNote=不会删除各 Agent（如 Claude Code、Codex）自己的对话记录。
chinesetraditional.UninstallAgentNote=不會刪除各 Agent（如 Claude Code、Codex）自己的對話記錄。
english.RegisterIrCommand=Registering the ir command...
chinesesimplified.RegisterIrCommand=正在注册 ir 命令...
chinesetraditional.RegisterIrCommand=正在註冊 ir 命令...
english.CleanupStartFailed=Iridium could not start its uninstall cleanup. Setup will continue removing program files.
chinesesimplified.CleanupStartFailed=Iridium 未能启动卸载清理。安装程序将继续移除程序文件。
chinesetraditional.CleanupStartFailed=Iridium 未能啟動解除安裝清理。安裝程式將繼續移除程式檔案。
english.CleanupCodeFailed=Iridium cleanup returned error %1. Some PATH, task or user-data cleanup may need to be repeated.
chinesesimplified.CleanupCodeFailed=Iridium 清理返回错误 %1。卸载后可能需要手动清理 PATH、任务计划或用户数据。
chinesetraditional.CleanupCodeFailed=Iridium 清理傳回錯誤 %1。解除安裝後可能需要手動清理 PATH、工作排程或使用者資料。

[Tasks]
Name: "startmenuicon"; Description: "{cm:StartMenuIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: checkedonce
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: checkedonce

[Files]
Source: "{#AppExe}"; DestDir: "{app}"; DestName: "iridium.exe"; Flags: ignoreversion
Source: "iridium.managed-user"; DestDir: "{app}"; DestName: ".iridium-setup"; Flags: ignoreversion

[InstallDelete]
; Earlier built-in installs put a single shortcut at the Programs root. Keep Inno's Start menu
; folder and the optional desktop shortcut managed solely by this wizard.
Type: files; Name: "{userprograms}\Iridium.lnk"

[Registry]
; Drop the old built-in installer's Add/Remove Programs entry. Inno owns the new one.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Uninstall\Iridium"; ValueType: none; Flags: deletekey

[Icons]
; Use the user's home directory as working directory so detached child processes never hold an open
; directory handle on {app} during uninstallation.
Name: "{autoprograms}\Iridium\Iridium"; Filename: "{app}\iridium.exe"; WorkingDir: "{code:UserHomeDir}"; IconFilename: "{app}\iridium.exe"; Comment: "Iridium"; Tasks: startmenuicon
Name: "{autoprograms}\Iridium\{cm:UninstallIcon}"; Filename: "{uninstallexe}"; IconFilename: "{app}\iridium.exe"; Comment: "{cm:UninstallIcon}"; Tasks: startmenuicon
Name: "{autodesktop}\Iridium"; Filename: "{app}\iridium.exe"; WorkingDir: "{code:UserHomeDir}"; IconFilename: "{app}\iridium.exe"; Comment: "Iridium"; Tasks: desktopicon

[Run]
; The program creates ir.cmd and adds its chosen program directory to the current user's PATH.
Filename: "{app}\iridium.exe"; Parameters: "install --place --prefix ""{app}"" --bin ""{app}"""; StatusMsg: "{cm:RegisterIrCommand}"; Flags: runhidden waituntilterminated
Filename: "{app}\iridium.exe"; Description: "{cm:LaunchProgram,Iridium}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; Files created after installation (the alias, updater side files and transaction remnants).
Type: files; Name: "{app}\ir.cmd"
Type: files; Name: "{app}\iridium.exe.prev"
Type: files; Name: "{app}\iridium.exe.back"
Type: files; Name: "{app}\iridium.exe.trial"
Type: files; Name: "{app}\iridium.exe.refused"
Type: files; Name: "{app}\iridium.exe.next"
Type: files; Name: "{app}\iridium.exe.old.*"
Type: filesandordirs; Name: "{app}\.iridium-update-*"
Type: filesandordirs; Name: "{app}\.iridium-install-*"
Type: filesandordirs; Name: "{app}\.iridium-restore-*"

[Code]
var
  PurgeUserData: Boolean;

function UserHomeDir(Param: String): String;
begin
  Result := GetEnv('USERPROFILE');
  if Result = '' then
    Result := ExpandConstant('{app}');
end;

function HasPurgeSwitch: Boolean;
var
  I: Integer;
begin
  Result := False;
  for I := 1 to ParamCount do
    if CompareText(ParamStr(I), '/PURGE') = 0 then
      Result := True;
end;

function InitializeUninstall(): Boolean;
var
  Prompt: String;
begin
  Result := True;
  PurgeUserData := HasPurgeSwitch;
  if UninstallSilent then
    Exit;

  Prompt := CustomMessage('UninstallPromptUser') + #13#10#13#10 +
    CustomMessage('UninstallYes') + #13#10 +
    CustomMessage('UninstallNo') + #13#10 +
    CustomMessage('UninstallCancel') + #13#10#13#10 +
    CustomMessage('UninstallAgentNote');

  case MsgBox(Prompt, mbConfirmation, MB_YESNOCANCEL or MB_DEFBUTTON2) of
    mrYes: PurgeUserData := True;
    mrNo: PurgeUserData := False;
    mrCancel: Result := False;
  end;
end;

procedure RunInstalledUninstaller;
var
  Exe, Params: String;
  Code: Integer;
begin
  Exe := ExpandConstant('{app}\iridium.exe');
  if not FileExists(Exe) then
    Exit;
  Params := 'uninstall --app --quiet --from-setup';
  if PurgeUserData then
    Params := Params + ' --purge';
  if not Exec(Exe, Params, ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, Code) then
    MsgBox(CustomMessage('CleanupStartFailed'),
      mbError, MB_OK)
  else if Code <> 0 then
    MsgBox(FmtMessage(CustomMessage('CleanupCodeFailed'), [IntToStr(Code)]),
      mbError, MB_OK);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RunInstalledUninstaller;
end;

procedure ParkExistingExe(Dir: String);
var
  Exe, Bak, Stamp: String;
  N: Integer;
begin
  Exe := AddBackslash(Dir) + 'iridium.exe';
  if not FileExists(Exe) then
    Exit;
  Stamp := GetDateTimeString('yyyymmddhhnnss', #0, #0);
  Bak := Exe + '.old.' + Stamp;
  N := 0;
  while FileExists(Bak) and not DeleteFile(Bak) do
  begin
    N := N + 1;
    Bak := Exe + '.old.' + Stamp + IntToStr(N);
  end;
  RenameFile(Exe, Bak);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep <> ssInstall then
    Exit;

  // Rename any existing binary in the target directory or legacy data directory so Inno can
  // write the new iridium.exe while background runtime/holders keep the old image mapped.
  // Pure-digit .old.<digits> names match Iridium's own cleanup rules.
  ParkExistingExe(ExpandConstant('{app}'));
  ParkExistingExe(ExpandConstant('{localappdata}\Iridium'));
end;
