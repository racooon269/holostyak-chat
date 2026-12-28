"""Create the two-file recipient archive. It never includes developer files."""
import sys
import hashlib
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

MSI_NAME = "HolostyakChat-1.0.1-win64.msi"
def assemble(msi, card, output):
    if msi.name != MSI_NAME or card.name != "START.html":
        raise ValueError(f"Expected {MSI_NAME} and START.html")
    files = {f.name: f.read_bytes() for f in (card, msi)}
    assert files[MSI_NAME].startswith(bytes.fromhex("d0cf11e0a1b11ae1"))
    assert MSI_NAME.encode() in files["START.html"] and b"@Xo1ostyak" in files["START.html"]
    with ZipFile(output, "x", ZIP_DEFLATED, compresslevel=8) as z:
        for name, data in files.items():
            z.writestr(name, data)
    with ZipFile(output) as z:
        assert z.testzip() is None and z.namelist() == list(files)
        assert all(z.read(k) == v for k,v in files.items())
    print(output.name, output.stat().st_size, hashlib.sha256(output.read_bytes()).hexdigest())

if __name__ == "__main__":
    assemble(*(Path(p).resolve() for p in sys.argv[1:]))
