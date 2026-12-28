"""Build a standalone Russian Windows Installer package. Windows, Python 3.11.
Run as python.exe -I -B installer/build.py HolostyakChat.exe new-directory
The destination must be new. No installation, custom actions or downloads.
"""
from pathlib import Path
import ctypes as C
from ctypes import wintypes as W
from hashlib import sha256
import struct
import sys
import warnings

warnings.filterwarnings("ignore", category=DeprecationWarning, module="__main__")
import msilib as m
from msilib import schema, sequence

PRODUCT = "Холостяк. Чат"
VERSION = "1.0.1"
PRODUCT_CODE = "{72F311A2-59C5-4563-B5A0-498F134E22C8}"
PREVIOUS_CODE = "{0DA650F8-39B1-4D56-88BB-D9FE25567384}"
UPGRADE_CODE = "{1E60F0A5-9530-4C4D-B6A4-84C58351A4EC}"
COMPONENT = "{27BE2F26-3ABF-453C-B8A6-2857CE6B1F36}"
MSI_FILE = "HolostyakChat-1.0.1-win64.msi"
ICO = Path(__file__).resolve().parents[1] / "winres" / "Chat.ico"


def native_database(path: Path):
    # Import the special neutral-codepage data before inserting non-ASCII text.
    dll = C.WinDLL("msi.dll")
    handle = W.UINT()
    def check(code):
        if code:
            raise OSError("Windows Installer error", code)
    if path.exists():
        raise FileExistsError(path)
    idt = path.parent / "page.idt"
    idt.write_bytes(b"\r\n\r\n1251\t_ForceCodepage\r\n")
    check(dll.MsiOpenDatabaseW(str(path), C.c_void_p(3), C.byref(handle)))
    try:
        check(dll.MsiDatabaseImportW(handle, str(path.parent), idt.name))
        check(dll.MsiDatabaseCommit(handle))
    finally:
        dll.MsiCloseHandle(handle)
    return m.OpenDatabase(str(path), m.MSIDBOPEN_TRANSACT)


def package(exe: Path, dest: Path):
    if not exe.is_file() or not ICO.is_file():
        raise FileNotFoundError("Build the EXE and include winres/Chat.ico first")
    dest.mkdir(parents=True, exist_ok=False)
    path, cab = dest / MSI_FILE, dest / "app.cab"
    m.FCICreate(str(cab), [(str(exe), "ChatExe")])
    db = native_database(path)
    def add(table, *rows):
        m.add_data(db, table, list(rows))
    try:
        for table in schema.tables:
            table.create(db)
        m.add_data(db, "_Validation", schema._Validation_records)
        summary = db.GetSummaryInformation(18)
        for key, value in [
            (m.PID_CODEPAGE, 1251), (m.PID_TITLE, "Installation Database"),
            (m.PID_SUBJECT, PRODUCT), (m.PID_AUTHOR, "Максим, Юга и Влада"),
            (m.PID_TEMPLATE, "x64;1049"), (m.PID_REVNUMBER, m.gen_uuid()),
            (m.PID_PAGECOUNT, 500), (m.PID_WORDCOUNT, 10),
            (m.PID_APPNAME, "Holostyak Chat Installer Builder"),
        ]:
            summary.SetProperty(key, value)
        summary.Persist()
        del summary
        add("Property",
            ("ProductName", PRODUCT), ("ProductVersion", VERSION),
            ("ProductCode", PRODUCT_CODE), ("UpgradeCode", UPGRADE_CODE),
            ("SecureCustomProperties", "HCOLDCHAT;HCNEWERCHAT"),
            ("ProductLanguage", "1049"), ("Manufacturer", "Максим, Юга и Влада"),
            ("ARPPRODUCTICON", "Chat.ico"), ("ARPNOMODIFY", "1"),
            ("ARPCOMMENTS", "Личная версия для Сергея Холостякова. Чтение чатов YouTube, Twitch и VK Видео Live."),
            ("DefaultUIFont", "ChatNormal"), ("INSTALLLEVEL", "1"))
        # No ALLUSERS or service, no autoplay, no Internet actions. Paths are
        # resolved by Windows Installer in the current user's own profile.
        add("Directory", ("TARGETDIR", None, "SourceDir"),
            ("LocalAppDataFolder", "TARGETDIR", "."),
            ("AppPrograms", "LocalAppDataFolder", "Programs"),
            ("ChatDir", "AppPrograms", "HCHAT|HolostyakChat"),
            ("DesktopFolder", "TARGETDIR", "."),
            ("ProgramMenuFolder", "TARGETDIR", "."))
        add("Feature", ("Client", None, PRODUCT, "Окно стримера и оверлей для OBS", 1, 1, "ChatDir", 0))
        add("Component", ("BaseApp", COMPONENT, "ChatDir", 256 | 4, None, "PerUserKey"))
        add("FeatureComponents", ("Client", "BaseApp"))
        add("Registry", ("PerUserKey", 1, r"Software\HolostyakChat", "InstallPath", "[ChatDir]", "BaseApp"))
        add("File", ("ChatExe", "BaseApp", "HCHAT.EXE|HolostyakChat.exe", exe.stat().st_size,
                     VERSION + ".0", "1049", 512 | 16384, 1))
        add("Media", (1, 1, None, "#app.cab", None, None))
        m.add_stream(db, "app.cab", str(cab))
        add("Icon", ("Chat.ico", m.Binary(str(ICO))))
        # Windows Installer can load the smallest image in a multi-size ICO.
        # Offer the welcome page a single high-resolution frame.
        icon = ICO.read_bytes()
        head = icon[:4] + struct.pack("<H", 1)
        i = next(i for i in range(6, 6 + 16 * struct.unpack_from("<H", icon, 4)[0], 16)
                 if icon[i] == 48 and icon[i + 1] == 48)
        size, offset = struct.unpack_from("<II", icon, i + 8)
        mark = dest / "welcome.ico"
        mark.write_bytes(head + icon[i:i+12] + struct.pack("<I", 22) + icon[offset:offset+size])
        add("Binary", ("ChatPicture", m.Binary(str(mark))))
        for k, directory in [("LaunchChat", "DesktopFolder"), ("MenuChat", "ProgramMenuFolder")]:
            add("Shortcut", (k, directory, "HCHAT|" + PRODUCT, "BaseApp", "[#ChatExe]", None,
                             "Открыть чаты Сергея", None, "Chat.ico", 0, 1, "ChatDir"))
        add("LaunchCondition", ("Installed OR (VersionNT64 >= 603 AND NOT ALLUSERS)",
             "Нужна 64-разрядная Windows 10 или 11. Установите программу только для своей учётной записи."),
            ("Installed OR NOT HCNEWERCHAT", "Уже установлена более новая версия чата."),
            (f'Installed OR NOT HCOLDCHAT OR (HCOLDCHAT = "{PREVIOUS_CODE}" AND UILevel = 5)',
             "Для обновления 1.0.0 откройте установщик двойным щелчком и подтвердите обновление."))
        # Only the previous per-user release is eligible. A later one is
        # detect-only. Windows Installer owns the transaction and rollback.
        add("Upgrade",
            (UPGRADE_CODE, "1.0.0", "1.0.0", "1049", 256 | 512, None, "HCOLDCHAT"),
            (UPGRADE_CODE, VERSION, None, None, 2, None, "HCNEWERCHAT"))
        # Only the standard file, shortcut and HKCU actions are required.
        needed = set("""LaunchConditions CostInitialize FileCost CostFinalize InstallValidate
            InstallInitialize ProcessComponents UnpublishFeatures RemoveRegistryValues
            RemoveShortcuts RemoveFiles RemoveFolders InstallFiles CreateShortcuts
            WriteRegistryValues RegisterUser RegisterProduct PublishFeatures PublishProduct
            InstallFinalize""".split())
        add("InstallExecuteSequence", *(x for x in sequence.InstallExecuteSequence if x[0] in needed),
            ("FindRelatedProducts", "NOT Installed", 50),
            ("RemoveExistingProducts", f'NOT Installed AND HCOLDCHAT = "{PREVIOUS_CODE}"', 1520))
        add("AdminExecuteSequence", *sequence.AdminExecuteSequence)
        add("AdminUISequence", *(x for x in sequence.AdminUISequence if x[2] > 0))
        add("InstallUISequence", *(x for x in sequence.InstallUISequence if x[0] in
            ("CostInitialize","FileCost","CostFinalize","LaunchConditions","ExecuteAction")),
            ("FindRelatedProducts", "NOT Installed", 50),
            ("Welcome", "NOT Installed AND NOT HCOLDCHAT", 1200),
            ("UpdateChat", "NOT Installed AND HCOLDCHAT", 1210),
            ("Success", "NOT REMOVE", -1),
            ("Stopped", None, -2), ("Failure", None, -3))
        add("TextStyle", ("ChatNormal", "Segoe UI", 9, 0x302620, 0),
            ("ChatTitle", "Segoe UI", 14, 0x302620, 1))
        def dialog(name, title, first, second, action="Закрыть", welcome=False):
            dlg = m.Dialog(db, name, 50, 50, 350, 184, 3, PRODUCT + " 1.0", "OK", "OK", "Cancel" if welcome else "OK")
            dlg.control("Mark", "Icon", 13, 10, 37, 37, 0x00700001, None, "ChatPicture", None, None)
            dlg.text("Headline", 53, 18, 290, 26, 3, "{\\ChatTitle}" + title)
            dlg.text("First", 18, 56, 315, 32, 3, first)
            dlg.text("Second", 18, 96, 315, 34, 3, second)
            dlg.control("Separator", "Line", 0, 140, 350, 1, 1, None, None, None, None)
            btn = dlg.pushbutton("OK", 156 if welcome else 240, 150, 94, 23, 3, action, "Cancel" if welcome else "OK")
            btn.event("EndDialog", "Return", "1", 1)
            if welcome:
                dlg.pushbutton("Cancel", 256, 150, 78, 23, 3, "Отмена", "OK").event("EndDialog", "Exit", "1", 1)
        dialog("Welcome", "Холостяк. Чат 1.0.1",
               "Сергей, спасибо за стримы! Твои каналы YouTube, Twitch и VK уже заполнены. Сохранение включено.",
               "Программа установится только для тебя. Ярлыки появятся на рабочем столе и в меню «Пуск». Автозапуска нет.",
               "Установить", True)
        dialog("UpdateChat", "Обновить чат до 1.0.1?",
               "На компьютере есть версия 1.0.0. Установщик заменит её на 1.0.1. Сохранённые каналы останутся.",
               "Сначала заверши работу старого чата кнопкой питания. Сохранение каналов будет включено по умолчанию.",
               "Обновить", True)
        dialog("Success", "Можно запускать",
               "Открой ярлык «Холостяк. Чат» на рабочем столе и нажми «Подключить мои каналы».",
               "Хорошего эфира!   Максим, Юга и Влада", "Готово")
        dialog("Stopped", "Установка отменена", "Чтобы вернуться к установке, открой этот файл ещё раз.", "")
        dialog("Failure", "Установка прервана", "Закрой предыдущую версию чата и проверь свободное место на диске.",
               "Также можно запустить переносную версию без установки.")
        db.Commit()
    finally:
        db.Close()
    print(path, path.stat().st_size, sha256(path.read_bytes()).hexdigest())


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("installer/build.py HolostyakChat.exe new-directory")
    package(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
