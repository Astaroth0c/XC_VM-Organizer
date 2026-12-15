#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif

[Setup]
AppId={{8B09D41B-AD87-4C2A-8F5E-5D3D8A1B7E61}
AppName=XC_VM Organizer
AppVersion={#AppVersion}
AppPublisher=XC_VM Organizer
DefaultDirName={localappdata}\Programs\XC_VM Organizer
DefaultGroupName=XC_VM Organizer
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir=..\..\release-package
OutputBaseFilename=XC_VM-Organizer-Setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=force
RestartApplications=no
UninstallDisplayIcon={app}\xcvm-organizer.exe
ArchitecturesInstallIn64BitMode=x64
ArchitecturesAllowed=x64

[Languages]
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Tasks]
Name: "desktopicon"; Description: "Criar atalho na Área de Trabalho"; GroupDescription: "Atalhos adicionais:"; Flags: checkedonce

[Files]
Source: "..\..\build\bin\xcvm-organizer.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\XC_VM Organizer"; Filename: "{app}\xcvm-organizer.exe"; WorkingDir: "{app}"
Name: "{autodesktop}\XC_VM Organizer"; Filename: "{app}\xcvm-organizer.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\xcvm-organizer.exe"; Description: "Abrir XC_VM Organizer"; Flags: nowait
