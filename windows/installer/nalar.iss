; Installer Nalar CBT untuk Windows. Dirakit oleh windows/rakit.ps1, yang
; mengisi Versi, Isi (folder berkas), Hasil, dan Kompresi.
#ifndef Kompresi
  #define Kompresi "lzma2/max"
#endif

[Setup]
AppId={{6E0D7A53-2B7C-4C55-9D0E-6C1B7F3E51A2}
AppName=Nalar CBT
AppVersion={#Versi}
AppVerName=Nalar CBT {#Versi}
AppPublisher=Sahilul
AppPublisherURL=https://nalarcbt.id
AppSupportURL=https://github.com/Sahilul/Nalar-CBT/issues
VersionInfoVersion={#VersiAngka}
DefaultDirName={autopf}\Nalar CBT
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=no
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.17763
OutputDir={#Hasil}
OutputBaseFilename=Nalar-CBT-Setup
Compression={#Kompresi}
SolidCompression=yes
SetupIconFile=..\panel\nalar.ico
UninstallDisplayIcon={app}\Pengelola Nalar CBT.exe
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
SetupLogging=yes
ShowLanguageDialog=no

[Languages]
Name: "id"; MessagesFile: "compiler:Default.isl,Indonesian.isl"

[Messages]
WelcomeLabel2=Installer ini memasang server ujian [name/ver] di PC ini. Siswa mengerjakan dari HP atau laptop lewat WiFi atau kabel jaringan sekolah.%n%nPC ini cukup menyala dan tersambung ke jaringan yang sama dengan siswa. Internet tidak dibutuhkan saat ujian.
ReadyLabel1=Nalar CBT siap dipasang di PC ini.
ReadyLabel2a=Baca dulu apa saja yang ditambahkan, lalu klik Pasang.
PreparingDesc=Bila Nalar sudah terpasang, datanya dicadangkan dulu.
FinishedLabel=Nalar CBT sudah terpasang dan menyala. Buka Pengelola Nalar CBT, lalu halaman admin, untuk mengisi data sekolah dan akun admin.
FinishedLabelNoIcons=Nalar CBT sudah terpasang dan menyala.
ConfirmUninstall=Lepas %1 dari PC ini?
RetryCancelSelectAction=Pilih tindakan
RetryCancelRetry=&Coba lagi
RetryCancelCancel=Batal
ExtractingLabel=Mengekstrak berkas...

[Files]
Source: "{#Isi}\nalar-pc.exe"; Flags: dontcopy
Source: "{#Isi}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[InstallDelete]
Type: filesandordirs; Name: "{app}\pgsql"
Type: filesandordirs; Name: "{app}\redis"

[Icons]
Name: "{autoprograms}\Pengelola Nalar CBT"; Filename: "{app}\Pengelola Nalar CBT.exe"
Name: "{autodesktop}\Pengelola Nalar CBT"; Filename: "{app}\Pengelola Nalar CBT.exe"

[Run]
Filename: "{app}\Pengelola Nalar CBT.exe"; Description: "Buka Pengelola Nalar CBT"; Flags: postinstall nowait skipifsilent runascurrentuser; Check: Berhasil
Filename: "{app}\Pengelola Nalar CBT.exe"; Flags: nowait runascurrentuser; Check: BukaPanel

[UninstallDelete]
Type: files; Name: "{app}\*.gagal"

[Code]
const
  KodeAdaSiswa = 3;

var
  Dihentikan, Selesai, Gagal: Boolean;
  PesanGagal: String;

function AdaParameter(const Nama: String): Boolean;
var
  I: Integer;
begin
  Result := False;
  for I := 1 to ParamCount do
    if CompareText(ParamStr(I), Nama) = 0 then
      Result := True;
end;

{ Menjalankan nalar-pc.exe. Pesannya dibaca dari berkas yang ditulis --hasil. }
function Jalankan(const Exe, Args: String; var Pesan: String): Integer;
var
  Kode, I: Integer;
  Isi: TArrayOfString;
  Berkas: String;
begin
  Berkas := ExpandConstant('{tmp}\hasil.txt');
  DeleteFile(Berkas);
  Pesan := '';
  if not Exec(Exe, Args + ' "--hasil=' + Berkas + '"', ExtractFileDir(Exe), SW_HIDE, ewWaitUntilTerminated, Kode) then
  begin
    Pesan := 'nalar-pc.exe tidak bisa dijalankan. ' + SysErrorMessage(Kode);
    Result := -1;
    exit;
  end;
  if LoadStringsFromFile(Berkas, Isi) then
    for I := 1 to GetArrayLength(Isi) - 1 do
      Pesan := Trim(Pesan + #13#10 + Isi[I]);
  Log(Format('%s: kode %d, %s', [Args, Kode, Pesan]));
  if (Kode <> 0) and (Pesan = '') then
    Pesan := Format('nalar-pc.exe berhenti dengan kode %d.', [Kode]);
  Result := Kode;
end;

procedure InitializeWizard;
begin
  WizardForm.ReadyMemo.WordWrap := True;
  WizardForm.ReadyMemo.ScrollBars := ssVertical;
end;

{ Isinya harus sama dengan yang dikerjakan pasangLayanan di internal/pc. }
function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo, MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result :=
    'Yang ditambahkan di PC ini:' + NewLine + NewLine +
    '- Dua layanan Windows, "Nalar CBT" dan "Nalar CBT - Database". Keduanya menyala sendiri setiap kali PC dihidupkan. Selama menyala, PC tidak tidur sendiri.' + NewLine +
    '- Aturan firewall "Nalar CBT", supaya HP dan laptop di jaringan sekolah bisa membuka Nalar di PC ini.' + NewLine +
    '- Program di ' + ExpandConstant('{app}') + '.' + NewLine +
    '- Data ujian di ' + ExpandConstant('{commonappdata}\Nalar CBT') + '.' + NewLine +
    '- Ikon Pengelola Nalar CBT di desktop dan menu Start.' + NewLine + NewLine +
    'Untuk melepasnya, buka Settings > Apps di Windows. Data ujian tetap disimpan, kecuali Anda memilih menghapusnya.';
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Kode: Integer;
  Exe, Args, Pesan: String;
begin
  Result := '';
  if not FileExists(ExpandConstant('{commonappdata}\Nalar CBT\pengaturan.json')) then
    exit;
  { Memakai program yang baru: perbaikan cara update ikut berlaku untuk versi lama. }
  ExtractTemporaryFile('nalar-pc.exe');
  Exe := ExpandConstant('{tmp}\nalar-pc.exe');
  Args := 'sebelum-ganti "--folder=' + ExpandConstant('{app}') + '"';
  WizardForm.PreparingLabel.Caption := 'Mencadangkan data...';
  WizardForm.PreparingLabel.Visible := True;
  Kode := Jalankan(Exe, Args, Pesan);
  if Kode = KodeAdaSiswa then
  begin
    if SuppressibleMsgBox(Pesan + '.'#13#10#13#10 + 'Bila dilanjutkan, layar ujian siswa terputus beberapa menit. Jawaban yang sudah tersimpan tetap aman. Tetap lanjutkan?',
      mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) <> IDYES then
    begin
      Result := 'Update dibatalkan karena ada siswa yang sedang mengerjakan ujian. Tidak ada yang berubah.';
      exit;
    end;
    Kode := Jalankan(Exe, Args + ' --paksa', Pesan);
  end;
  Dihentikan := True;
  if Kode <> 0 then
    Result := Pesan;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep <> ssPostInstall then
    exit;
  WizardForm.StatusLabel.Caption := 'Menyiapkan database dan menyalakan Nalar. Biasanya satu sampai tiga menit.';
  WizardForm.FilenameLabel.Caption := '';
  WizardForm.ProgressGauge.Style := npbstMarquee;
  Selesai := True;
  if Jalankan(ExpandConstant('{app}\nalar-pc.exe'), 'siapkan', PesanGagal) = 0 then
    exit;
  Gagal := True;
  SuppressibleMsgBox(PesanGagal + #13#10#13#10 + 'Catatan lengkap ada di folder C:\ProgramData\Nalar CBT\log.', mbCriticalError, MB_OK, IDOK);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpFinished) and Gagal then
  begin
    WizardForm.FinishedHeadingLabel.Caption := 'Belum selesai';
    WizardForm.FinishedLabel.Caption := PesanGagal;
  end;
end;

function Berhasil: Boolean;
begin
  Result := not Gagal;
end;

function BukaPanel: Boolean;
begin
  Result := WizardSilent and AdaParameter('/BUKAPANEL');
end;

function GetCustomSetupExitCode: Integer;
begin
  Result := 0;
  if Gagal then
    Result := 10;
end;

{ Dibatalkan setelah layanan dimatikan: nyalakan lagi versi yang masih ada. }
procedure DeinitializeSetup;
var
  Kode: Integer;
begin
  if Dihentikan and not Selesai then
    Exec(ExpandConstant('{app}\nalar-pc.exe'), 'mulai', ExpandConstant('{app}'), SW_HIDE, ewWaitUntilTerminated, Kode);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  Args, Pesan: String;
begin
  if CurUninstallStep <> usUninstall then
    exit;
  Args := 'copot';
  if UninstallSilent then
  begin
    if AdaParameter('/HAPUSDATA') then
      Args := Args + ' --hapus-data';
  end
  else if MsgBox('Hapus juga semua data: soal, siswa, nilai, foto, dan cadangan di PC ini?'#13#10#13#10 + 'Pilih No bila Nalar akan dipasang lagi. Datanya langsung terpakai saat dipasang ulang.',
    mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
    if MsgBox('Data yang dihapus tidak bisa dikembalikan. Yakin hapus semuanya?', mbError, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      Args := Args + ' --hapus-data';
  if Jalankan(ExpandConstant('{app}\nalar-pc.exe'), Args, Pesan) <> 0 then
    if not UninstallSilent then
      MsgBox(Pesan, mbError, MB_OK);
end;
