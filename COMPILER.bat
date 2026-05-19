@echo off
title Compilation - Correction IA (Go)

echo.
echo  ==========================================
echo     COMPILATION - Correction IA
echo  ==========================================
echo.

go version >nul 2>&1
if errorlevel 1 (
    echo  [ERREUR] Go n'est pas installe.
    echo  Installez-le depuis : https://go.dev/dl/
    echo  Choisissez : go1.x.x.windows-amd64.msi
    echo  Cochez bien : Add Go to PATH
    pause
    exit /b 1
)
echo  [OK] Go detecte :
go version
echo.
echo  [1/3] Telechargement des dependances...
go get github.com/atotto/clipboard@latest
go get github.com/getlantern/systray@latest
go mod tidy
if errorlevel 1 (
    echo  [ERREUR] Echec du telechargement. Verifiez internet.
    pause
    exit /b 1
)
echo  [OK] Dependances OK.
echo.
echo  [2/3] Compilation...
go build -ldflags "-H windowsgui" -o CorrectionIA.exe .
if errorlevel 1 (
    echo  [ERREUR] Compilation echouee.
    pause
    exit /b 1
)
echo  [OK] CorrectionIA.exe genere !
echo.
echo  [3/3] Verification...
if exist CorrectionIA.exe (
    echo  [OK] Fichier pret a etre distribue.
) else (
    echo  [ERREUR] Fichier introuvable.
    pause
    exit /b 1
)
echo.
echo  ==========================================
echo   Compilation terminee !
echo  ==========================================
echo.
echo   Distribuez ces 2 fichiers a vos amis :
echo   - CorrectionIA.exe
echo   - config.ini
echo.
echo   Vos amis n'ont besoin de rien installer.
echo.
pause
