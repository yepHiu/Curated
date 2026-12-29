#define CuratedWindowsSupport "__WINDOWS_SUPPORT__"
#include "__WINDOWS_SUPPORT__\Languages.iss"

[Setup]
AppName=Curated Full
AppVersion=__VERSION__
AppPublisher=Curated
AppPublisherURL=https://github.com/yepHiu/Curated
AppSupportURL=https://github.com/yepHiu/Curated/issues
AppUpdatesURL=https://github.com/yepHiu/Curated/releases
VersionInfoVersion=__VERSION__
VersionInfoCompany=Curated
VersionInfoProductName=Curated Full
VersionInfoDescription=Curated Full Setup
VersionInfoCopyright=Copyright (C) Curated
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; The migration helper validates installation identity and closes exact processes.
CloseApplications=no
RestartApplications=no
CreateAppDir=no
Uninstallable=no
DisableWelcomePage=no
SetupLogging=yes
SetupMutex=Curated.Setup.Curated.Full
SetupIconFile=__SETUP_ICON__
OutputDir=__OUTPUT__
OutputBaseFilename=__BASENAME__
; Embedded standalone installers are already LZMA2-compressed; avoid double compression.
Compression=none
WizardStyle=modern
WizardImageFile=__WINDOWS_SUPPORT__\assets\wizard-large.bmp
WizardSmallImageFile=__WINDOWS_SUPPORT__\assets\wizard-small.bmp
WizardImageStretch=yes
ShowLanguageDialog=yes
LanguageDetectionMethod=uilanguage

[Files]
Source: "__MIGRATION_HELPER__"; DestName: "curated-migrate.exe"; Flags: dontcopy
Source: "__SERVER_INSTALLER__"; DestName: "server-setup.exe"; Flags: dontcopy nocompression
Source: "__DESKTOP_INSTALLER__"; DestName: "desktop-setup.exe"; Flags: dontcopy nocompression

[Code]
var
  Failure, LegacyDirectory: String;
  CloseApproved: Boolean;
  DataPage: TInputDirWizardPage;
  ConfigPage: TInputFileWizardPage;
  InstallProgress: TOutputProgressWizardPage;

procedure InitializeWizard;
var
  DataRoot: String;
begin
  if not RegQueryStringValue(HKLM64, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{8C9E9E66-7058-4D09-9F9A-8AFD060A7E1B}_is1', 'InstallLocation', LegacyDirectory) then
    if not RegQueryStringValue(HKLM32, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{8C9E9E66-7058-4D09-9F9A-8AFD060A7E1B}_is1', 'InstallLocation', LegacyDirectory) then
      RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{8C9E9E66-7058-4D09-9F9A-8AFD060A7E1B}_is1', 'InstallLocation', LegacyDirectory);
  DataPage := CreateInputDirPage(wpWelcome, CustomMessage('UpgradeTitle'),
    CustomMessage('UpgradeSubtitle'),
    CustomMessage('UpgradeDetails'), False, '');
  DataPage.Add(CustomMessage('DataDirectory'));
  DataRoot := GetEnv('CURATED_DATA_DIR');
  if DataRoot = '' then DataRoot := ExpandConstant('{localappdata}\Curated');
  DataPage.Values[0] := ExpandConstant('{param:LEGACYDATADIR|' + DataRoot + '}');
  ConfigPage := CreateInputFilePage(DataPage.ID, CustomMessage('ConfigTitle'),
    CustomMessage('ConfigSubtitle'),
    CustomMessage('ConfigDetails'));
  ConfigPage.Add(CustomMessage('ConfigFile'), CustomMessage('ConfigFilter'), '');
  ConfigPage.Values[0] := ExpandConstant('{param:LEGACYCONFIG|}');
  InstallProgress := CreateOutputProgressPage(CustomMessage('FullProgressTitle'), CustomMessage('FullProgressSubtitle'));
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := (LegacyDirectory = '') and ((PageID = DataPage.ID) or (PageID = ConfigPage.ID));
end;

{ Confirm before any migration or silent child setup can close an application. }
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  CloseApproved := False;
  if WizardSilent then begin
    CloseApproved := ExpandConstant('{param:CLOSECURATED|0}') = '1';
    { Unlike the component installers, the legacy helper performs shutdown itself. }
    if (LegacyDirectory <> '') and not CloseApproved then
      Result := CustomMessage('RunningAgain');
    exit;
  end;
  if (LegacyDirectory = '') and
     not RegKeyExists(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.Server_is1') and
     not RegKeyExists(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.Desktop_is1') then exit;
  CloseApproved := MsgBox(CustomMessage('FullCloseQuestion'), mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
  if not CloseApproved then Result := CustomMessage('FullCloseDeclined');
end;

function RunMigration(Action: String): Boolean;
var
  Code: Integer;
  Parameters, ErrorPath: String;
  ErrorText: AnsiString;
begin
  ExtractTemporaryFile('curated-migrate.exe');
  ErrorPath := ExpandConstant('{tmp}\curated-migration-error.txt');
  DeleteFile(ErrorPath);
  Parameters := '-action ' + Action + ' -error-file "' + ErrorPath + '"';
  if LegacyDirectory <> '' then begin
    Parameters := Parameters + ' -data-root "' + AddBackslash(DataPage.Values[0]) + '."';
    if ConfigPage.Values[0] <> '' then Parameters := Parameters + ' -config "' + ConfigPage.Values[0] + '"';
  end;
  Result := Exec(ExpandConstant('{tmp}\curated-migrate.exe'), Parameters, '', SW_HIDE, ewWaitUntilTerminated, Code);
  if Result then Result := Code = 0;
  if not Result then begin
    Failure := CustomMessage('UpgradeFailed');
    if LoadStringFromFile(ErrorPath, ErrorText) then Failure := Failure + #13#10 + UTF8Decode(ErrorText);
    SuppressibleMsgBox(Failure, mbError, MB_OK, IDOK);
  end;
end;

function InstallComponent(Name, Version, Installer: String): Boolean;
var
  Installed, Params: String;
  OldVersion, NewVersion: Int64;
  Code: Integer;
begin
  Result := False;
  if RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.' + Name + '_is1', 'DisplayVersion', Installed) then begin
    if not StrToVersion(Installed, OldVersion) or not StrToVersion(Version, NewVersion) then begin
      Failure := FmtMessage(CustomMessage('VersionUnreadable'), [Name]);
      exit;
    end;
    if ComparePackedVersion(OldVersion, NewVersion) >= 0 then begin
      Log(Name + ' already installed at ' + Installed + '; reusing component.');
      Result := True;
      exit;
    end;
  end;
  ExtractTemporaryFile(Installer);
  Params := '/VERYSILENT /SUPPRESSMSGBOXES /SP- /NORESTART /NOLAUNCH=1 /LANG=' + ActiveLanguage + ' /LOG="' + ExpandConstant('{tmp}\Curated-') + Name + '-install.log"';
  if CloseApproved then
    Params := Params + ' /CLOSECURATED=1';
  if not Exec(ExpandConstant('{tmp}\') + Installer, Params, '', SW_HIDE, ewWaitUntilTerminated, Code) then
    Failure := FmtMessage(CustomMessage('InstallerStartFailed'), [Name])
  else if (Code <> 0) and (Code <> 3010) then
    Failure := FmtMessage(CustomMessage('InstallerFailed'), [Name, IntToStr(Code)])
  else Result := True;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ServerOK, DesktopOK: Boolean;
  Directory: String;
  Code: Integer;
begin
  if CurStep <> ssPostInstall then exit;
  InstallProgress.SetProgress(0, 4);
  InstallProgress.Show;
  try
    InstallProgress.SetText(CustomMessage('FullPreparing'), '');
    if not RunMigration('prepare') then exit;
    InstallProgress.SetProgress(1, 4);
    InstallProgress.SetText(CustomMessage('FullInstallingServer'), '');
    ServerOK := InstallComponent('Server', '__SERVER_VERSION__', 'server-setup.exe');
    if not ServerOK then begin
      SuppressibleMsgBox(Failure + #13#10 + CustomMessage('ServerFailed'), mbError, MB_OK, IDOK);
      exit;
    end;
    InstallProgress.SetProgress(2, 4);
    InstallProgress.SetText(CustomMessage('FullInstallingDesktop'), '');
    DesktopOK := InstallComponent('Desktop', '__DESKTOP_VERSION__', 'desktop-setup.exe');
    if not DesktopOK then begin
      SuppressibleMsgBox(Failure + #13#10 + CustomMessage('DesktopFailed'), mbError, MB_OK, IDOK);
      exit;
    end;
    InstallProgress.SetProgress(3, 4);
    InstallProgress.SetText(CustomMessage('FullFinishing'), '');
    if not RunMigration('complete') then exit;
    InstallProgress.SetProgress(4, 4);
  finally
    InstallProgress.Hide;
  end;
  if ExpandConstant('{param:NOLAUNCH|0}') = '1' then exit;
  if RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.Server_is1', 'InstallLocation', Directory) then
    Exec(AddBackslash(Directory) + 'curated.exe', '-mode tray -autostart', Directory, SW_HIDE, ewNoWait, Code);
  if RegQueryStringValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.Desktop_is1', 'InstallLocation', Directory) then
    Exec(AddBackslash(Directory) + 'Curated Desktop.exe', '--curated-connect-local', Directory, SW_SHOWNORMAL, ewNoWait, Code);
end;

function GetCustomSetupExitCode: Integer;
begin
  if Failure <> '' then Result := 1 else Result := 0;
end;
