; Installer HRIS Go (Inno Setup 6)
; Build lewat: powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Version 1.2.3
; Lihat docs/sistem-update.md.

#ifndef MyAppVersion
  #define MyAppVersion "1.0.0"
#endif
#ifndef MySourceDir
  #define MySourceDir "..\dist\release-bundle"
#endif

#define MyAppName "HRIS Go"

[Setup]
AppId={{B7C1D7E4-5C2A-4C38-9F4E-2A6B1F0D9C11}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher=HRIS
DefaultDirName={autopf}\HRIS Go
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
OutputDir=..\dist
OutputBaseFilename=HRIS-Setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\hris.exe
SetupLogging=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Buat shortcut di Desktop"; GroupDescription: "Shortcut:"
Name: "autostart"; Description: "Jalankan server otomatis saat Windows login"; GroupDescription: "Startup:"; Flags: unchecked

[Files]
Source: "{#MySourceDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Dirs]
Name: "{app}"; Permissions: users-modify
Name: "{app}\web"; Permissions: users-modify
Name: "{app}\storage"; Permissions: users-modify
Name: "{app}\update-staging"; Permissions: users-modify

[Icons]
Name: "{group}\HRIS Go"; Filename: "{app}\start.bat"; WorkingDir: "{app}"
Name: "{group}\Uninstall HRIS Go"; Filename: "{uninstallexe}"
Name: "{autodesktop}\HRIS Go"; Filename: "{app}\start.bat"; WorkingDir: "{app}"; Tasks: desktopicon
Name: "{commonstartup}\HRIS Go Server"; Filename: "{app}\scripts\start-boot.bat"; WorkingDir: "{app}"; Tasks: autostart

[Run]
Filename: "{app}\start.bat"; WorkingDir: "{app}"; Description: "Jalankan server HRIS Go sekarang"; Flags: postinstall nowait skipifsilent shellexec

[Code]
var
  AppPage: TInputQueryWizardPage;
  DBPage: TInputQueryWizardPage;

function ValidPort(const S: string): Boolean;
var
  N: Integer;
begin
  N := StrToIntDef(Trim(S), -1);
  Result := (N >= 1) and (N <= 65535);
end;

procedure InitializeWizard;
begin
  AppPage := CreateInputQueryPage(wpSelectDir,
    'Konfigurasi Aplikasi',
    'Port server HRIS Go dan koneksi ke server update (opsional).',
    'Nilai ini disimpan ke file .env di folder instalasi.');
  AppPage.Add('Port aplikasi (default 8090):', False);
  AppPage.Add('URL server update (opsional, mis. https://update.domainmu.com):', False);
  AppPage.Add('API key aplikasi HRIS di server update (opsional):', False);
  AppPage.Values[0] := '8090';
  AppPage.Values[1] := '';
  AppPage.Values[2] := '';

  DBPage := CreateInputQueryPage(AppPage.ID,
    'Koneksi Database MySQL',
    'MySQL harus sudah berjalan dan dapat diakses dari komputer ini.',
    'Aplikasi akan membuat database baru, menulis skema, akun awal, dan pengaturan dasar.');
  DBPage.Add('Host MySQL:', False);
  DBPage.Add('Port MySQL:', False);
  DBPage.Add('Nama database:', False);
  DBPage.Add('User MySQL:', False);
  DBPage.Add('Password MySQL:', True);
  DBPage.Values[0] := '127.0.0.1';
  DBPage.Values[1] := '3306';
  DBPage.Values[2] := 'hris_go';
  DBPage.Values[3] := 'root';
  DBPage.Values[4] := '';
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID = AppPage.ID then
  begin
    if not ValidPort(AppPage.Values[0]) then
    begin
      MsgBox('Port aplikasi tidak valid. Isi angka 1-65535.', mbError, MB_OK);
      Result := False;
    end;
  end
  else if CurPageID = DBPage.ID then
  begin
    if Trim(DBPage.Values[0]) = '' then
    begin
      MsgBox('Host MySQL wajib diisi.', mbError, MB_OK);
      Result := False;
    end
    else if not ValidPort(DBPage.Values[1]) then
    begin
      MsgBox('Port MySQL tidak valid. Isi angka 1-65535.', mbError, MB_OK);
      Result := False;
    end
    else if Trim(DBPage.Values[2]) = '' then
    begin
      MsgBox('Nama database wajib diisi.', mbError, MB_OK);
      Result := False;
    end
    else if Trim(DBPage.Values[3]) = '' then
    begin
      MsgBox('User MySQL wajib diisi.', mbError, MB_OK);
      Result := False;
    end;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  EnvPath, ExePath, EnvContent: string;
  UpdateEnabled: string;
  ResultCode: Integer;
begin
  if CurStep = ssPostInstall then
  begin
    EnvPath := ExpandConstant('{app}\.env');
    if FileExists(EnvPath) then
    begin
      // Instalasi sudah ada: pertahankan .env, database, dan storage.
      // Pembaruan versi seharusnya lewat tombol Update di aplikasi.
      exit;
    end;

    if Trim(AppPage.Values[1]) <> '' then
      UpdateEnabled := '1'
    else
      UpdateEnabled := '0';

    EnvContent :=
      'APP_PORT=' + Trim(AppPage.Values[0]) + #13#10 +
      'APP_ENV=production' + #13#10 +
      'APP_TIMEZONE=Asia/Jakarta' + #13#10 +
      'DB_HOST=' + Trim(DBPage.Values[0]) + #13#10 +
      'DB_PORT=' + Trim(DBPage.Values[1]) + #13#10 +
      'DB_NAME=' + Trim(DBPage.Values[2]) + #13#10 +
      'DB_USER=' + Trim(DBPage.Values[3]) + #13#10 +
      'DB_PASSWORD=' + DBPage.Values[4] + #13#10 +
      'WEB_DIR=./web/dist' + #13#10 +
      'STORAGE_DIR=storage' + #13#10 +
      'UPDATE_ENABLED=' + UpdateEnabled + #13#10 +
      'UPDATE_SERVER_URL=' + Trim(AppPage.Values[1]) + #13#10 +
      'UPDATE_APP_SLUG=hris' + #13#10 +
      'UPDATE_API_KEY=' + Trim(AppPage.Values[2]) + #13#10 +
      'UPDATE_PLATFORM=windows' + #13#10 +
      'UPDATE_CHECK_INTERVAL_HOURS=6' + #13#10 +
      'UPDATE_STAGING_DIR=./update-staging' + #13#10;

    if not SaveStringToFile(EnvPath, EnvContent, False) then
    begin
      MsgBox('Gagal menulis file .env di ' + ExpandConstant('{app}') + '.', mbError, MB_OK);
      RaiseException('Gagal menulis .env.');
    end;

    ExePath := ExpandConstant('{app}\hris.exe');
    if not Exec(ExePath, 'provision', ExpandConstant('{app}'), SW_SHOW, ewWaitUntilTerminated, ResultCode) then
    begin
      MsgBox('Gagal menjalankan provisioning hris.exe: ' + SysErrorMessage(ResultCode), mbError, MB_OK);
      RaiseException('Provisioning tidak dapat dijalankan.');
    end;
    if ResultCode <> 0 then
    begin
      MsgBox('Provisioning database gagal (kode keluar ' + IntToStr(ResultCode) + ').' + #13#10 +
        'Periksa host/port/user/password MySQL lalu jalankan ulang installer.', mbError, MB_OK);
      RaiseException('Provisioning database gagal.');
    end;
  end;
end;
