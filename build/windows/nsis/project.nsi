Unicode true

# The installer of FinancePlus: per user, no administrator prompt. Uninstalling removes the program
# and keeps the person's data unless they mark the option for it, which asks twice.
# tools/release builds it and passes ARG_WAILS_AMD64_BINARY, ARG_LICENSE_DIR, ARG_OUTFILE and
# INFO_PRODUCTVERSION; wails_tools.nsh is Wails' own and fills the other defines.

!ifndef ARG_LICENSE_DIR
    !error "Build the installer with task release:artifacts."
!endif

!define WAILS_INSTALL_SCOPE "user"
!define REQUEST_EXECUTION_LEVEL "user"

!include "wails_tools.nsh"

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

ManifestDPIAware true

!include "MUI2.nsh"
!include "Sections.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

# The list is narrow: the section names are short and the rest is said above and beside it.
!define MUI_COMPONENTSPAGE_TEXT_TOP "$(UnTop)"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE un.confirmData
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES

# The first language is the fallback; Windows in Portuguese picks the second.
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "PortugueseBR"

LangString SecProgram ${LANG_ENGLISH} "The program"
LangString SecProgram ${LANG_PORTUGUESEBR} "O programa"
LangString SecData ${LANG_ENGLISH} "Remove my data"
LangString SecData ${LANG_PORTUGUESEBR} "Remover meus dados"
LangString UnTop ${LANG_ENGLISH} "Your profiles stay on this computer unless you also mark the option to remove your data."
LangString UnTop ${LANG_PORTUGUESEBR} "Seus perfis continuam neste computador, a menos que você marque também a opção de remover seus dados."
LangString DescProgram ${LANG_ENGLISH} "The program and its shortcuts."
LangString DescProgram ${LANG_PORTUGUESEBR} "O programa e os atalhos."
LangString DescData ${LANG_ENGLISH} "Profiles, backups, settings and saved passwords of this computer. It cannot be undone."
LangString DescData ${LANG_PORTUGUESEBR} "Perfis, cópias de segurança, configurações e senhas salvas deste computador. Não dá para desfazer."
LangString ConfirmData ${LANG_ENGLISH} "This removes every profile on this computer, their backups, the settings and the saved passwords.$\r$\n$\r$\nIt cannot be undone. Folders used for sync are not touched.$\r$\n$\r$\nRemove the data?"
LangString ConfirmData ${LANG_PORTUGUESEBR} "Isto apaga todos os perfis deste computador, as cópias de segurança deles, as configurações e as senhas salvas.$\r$\n$\r$\nNão dá para desfazer. As pastas de sincronização não são tocadas.$\r$\n$\r$\nApagar os dados?"
LangString CloseApp ${LANG_ENGLISH} "FinancePlus seems to be open. Close it and run the uninstaller again."
LangString CloseApp ${LANG_PORTUGUESEBR} "O FinancePlus parece estar aberto. Feche-o e execute a desinstalação de novo."
LangString DataFailed ${LANG_ENGLISH} "The data could not be removed, so the program was left installed. Close FinancePlus and run the uninstaller again."
LangString DataFailed ${LANG_PORTUGUESEBR} "Não foi possível apagar os dados, então o programa continua instalado. Feche o FinancePlus e execute a desinstalação de novo."

Name "${INFO_PRODUCTNAME}"
OutFile "${ARG_OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
ShowInstDetails show

Function .onInit
    !insertmacro wails.checkArchitecture
FunctionEnd

# Installing over an older version replaces these files and nothing else: no uninstall runs first.
Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    !insertmacro wails.files
    File "${ARG_LICENSE_DIR}\LICENSE"
    File "${ARG_LICENSE_DIR}\THIRD_PARTY_NOTICES.txt"

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.writeUninstaller
SectionEnd

# The sections run in this order: the data goes first, while the program that removes it is there.
Section "un.$(SecProgram)" SecProgram
    SectionIn RO
SectionEnd

# Unmarked by default, so a silent uninstall never reaches it.
Section /o "un.$(SecData)" SecData
    !insertmacro wails.setShellContext
    ClearErrors
    ExecWait '"$INSTDIR\${PRODUCT_EXECUTABLE}" --remove-local-data' $0
    IfErrors failed
    StrCmp $0 "0" removed failed
    failed:
        MessageBox MB_OK|MB_ICONSTOP "$(DataFailed)" /SD IDOK
        SetErrorLevel 2
        Abort
    removed:
    RMDir /r "$APPDATA\${PRODUCT_EXECUTABLE}" # WebView2 data
SectionEnd

Section "-un.files"
    !insertmacro wails.setShellContext

    ClearErrors
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    IfErrors 0 deleted
        MessageBox MB_OK|MB_ICONSTOP "$(CloseApp)" /SD IDOK
        SetErrorLevel 2
        Abort
    deleted:

    # Only what was installed: the person may have chosen a folder that holds other things.
    Delete "$INSTDIR\LICENSE"
    Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.deleteUninstaller
    RMDir "$INSTDIR"
SectionEnd

!insertmacro MUI_UNFUNCTION_DESCRIPTION_BEGIN
    !insertmacro MUI_DESCRIPTION_TEXT ${SecProgram} "$(DescProgram)"
    !insertmacro MUI_DESCRIPTION_TEXT ${SecData} "$(DescData)"
!insertmacro MUI_UNFUNCTION_DESCRIPTION_END

Function un.confirmData
    SectionGetFlags ${SecData} $0
    IntOp $0 $0 & ${SF_SELECTED}
    IntCmp $0 0 done
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$(ConfirmData)" /SD IDNO IDYES done
    Abort
    done:
FunctionEnd
