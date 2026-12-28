"""Read the MSI and resolve its paths with the Windows Installer API.
Only costing actions run. This does not execute the installation sequence.
"""
from pathlib import Path
import ctypes as C
from ctypes import wintypes as W
import os
import sys
import warnings
warnings.filterwarnings("ignore", category=DeprecationWarning, module="__main__")
import msilib as m


def records(db, table):
    v = db.OpenView("SELECT * FROM `%s`" % table)
    v.Execute(None)
    try:
        while r := v.Fetch():
            yield [r.GetString(i+1) for i in range(r.GetFieldCount())]
    finally:
        v.Close()


def inspect(path):
    db = m.OpenDatabase(str(path), m.MSIDBOPEN_READONLY)
    try:
        info = db.GetSummaryInformation(0)
        assert info.GetProperty(m.PID_CODEPAGE) == 1251
        assert info.GetProperty(m.PID_WORDCOUNT) == 10
        assert info.GetProperty(m.PID_TEMPLATE) == b"x64;1049"
        del info
        props = dict(records(db, "Property"))
        assert "ALLUSERS" not in props and props["ProductVersion"] == "1.0.1"
        assert props["ProductName"] == "Холостяк. Чат"
        assert not list(records(db, "CustomAction"))
        reg = list(records(db, "Registry"))
        assert len(reg) == 1 and reg[0][1] == "1"
        shortcuts = list(records(db, "Shortcut"))
        assert sorted(x[1] for x in shortcuts) == ["DesktopFolder", "ProgramMenuFolder"]
        for x in shortcuts:
            assert x[2] == "HCHAT|Холостяк. Чат" and x[4] == "[#ChatExe]" and not x[5]
            assert x[8] == "Chat.ico" and x[11] == "ChatDir"
        files = list(records(db, "File"))
        assert len(files) == 1 and files[0][0] == "ChatExe"
        assert files[0][2].split("|")[-1] == "HolostyakChat.exe"
        assert int(files[0][3]) > 1048576
        actions = {key: (cond, int(n)) for key, cond, n in records(db, "InstallExecuteSequence")}
        seq = {key: v[1] for key, v in actions.items()}
        assert seq["InstallInitialize"] < seq["InstallFiles"] < seq["CreateShortcuts"] < seq["InstallFinalize"]
        assert seq["WriteRegistryValues"] < seq["InstallFinalize"]
        assert not {"InstallServices","StartServices"}.intersection(seq)
        assert seq["FindRelatedProducts"] < seq["LaunchConditions"]
        assert seq["InstallInitialize"] < seq["RemoveExistingProducts"] < seq["ProcessComponents"]
        upgrades = {r[-1]:r for r in records(db, "Upgrade")}
        assert set(upgrades) == {"HCOLDCHAT", "HCNEWERCHAT"}
        assert upgrades["HCOLDCHAT"][:5] == [props["UpgradeCode"],"1.0.0","1.0.0","1049","768"]
        assert upgrades["HCNEWERCHAT"][4] == "2"
        previous = "{0DA650F8-39B1-4D56-88BB-D9FE25567384}"
        assert props["ProductCode"] != previous
        assert actions["RemoveExistingProducts"][0] == f'NOT Installed AND HCOLDCHAT = "{previous}"'
        assert props["SecureCustomProperties"] == "HCOLDCHAT;HCNEWERCHAT"
        conditions = dict(records(db, "LaunchCondition"))
        assert f'Installed OR NOT HCOLDCHAT OR (HCOLDCHAT = "{previous}" AND UILevel = 5)' in conditions
        assert "Installed OR NOT HCNEWERCHAT" in conditions
        ui = {key: (cond, int(n)) for key, cond, n in records(db, "InstallUISequence")}
        assert ui["FindRelatedProducts"][1] < ui["LaunchConditions"][1] < ui["Welcome"][1]
        assert ui["Welcome"][0] == "NOT Installed AND NOT HCOLDCHAT"
        assert ui["UpdateChat"][0] == "NOT Installed AND HCOLDCHAT"
        assert ui["Welcome"][1] < ui["UpdateChat"][1] < ui["ExecuteAction"][1]
        buttons = {(r[1], r[2], r[3]) for r in records(db, "ControlEvent") if r[0] == "UpdateChat"}
        assert buttons == {("OK", "EndDialog", "Return"), ("Cancel", "EndDialog", "Exit")}
        print("PASS 1.0.0 update only, explicit confirmation, cancel button and downgrade guard")
        assert set(d[0] for d in records(db, "Dialog")) == {"Welcome", "UpdateChat", "Stopped", "Failure", "Success"}
        print("PASS Installer tables, Russian text, per-user files and shortcuts")
    finally:
        db.Close()
    dll = C.WinDLL("msi.dll")
    ph = W.UINT()
    def check(code):
        if code:
            raise OSError("Windows Installer error", code)
    before = dll.MsiQueryProductStateW(props["ProductCode"])
    dll.MsiSetInternalUI(2, None)
    check(dll.MsiOpenPackageExW(str(path), 1, C.byref(ph)))
    try:
        for action in ("CostInitialize", "FileCost", "CostFinalize"):
            check(dll.MsiDoActionW(ph, action))
        def get(f, name):
            buf = C.create_unicode_buffer(2048)
            size = W.DWORD(len(buf))
            check(f(ph, name, buf, C.byref(size)))
            return buf.value
        assert get(dll.MsiGetPropertyW, "ALLUSERS") == ""
        assert get(dll.MsiGetPropertyW, "VersionNT64")
        for folder in ("ChatDir", "DesktopFolder", "ProgramMenuFolder"):
            target = Path(get(dll.MsiGetTargetPathW, folder))
            assert target.is_absolute()
            if folder == "ChatDir":
                assert target == Path(os.environ["LOCALAPPDATA"]) / "Programs" / "HolostyakChat", target
            print("PASS resolved", folder)
        assert dll.MsiEvaluateConditionW(ph, "Installed OR (VersionNT64 >= 603 AND NOT ALLUSERS)") == 1
        print("PASS launch condition and Windows Installer costing")
    finally:
        dll.MsiCloseHandle(ph)
    assert dll.MsiQueryProductStateW(props["ProductCode"]) == before
    print("ProductState unchanged", before)


if __name__ == "__main__":
    inspect(Path(sys.argv[1]).resolve())
