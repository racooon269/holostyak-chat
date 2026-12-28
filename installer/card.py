"""Produce a self-contained, offline first-run card with the app artwork."""
import base64
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
def render():
    page = (HERE / "start.tmpl.html").read_text(encoding="utf-8")
    for item in ("gift", "landscape", "badge"):
        data = (HERE.parent / "web" / (item + ".svg")).read_bytes()
        page = page.replace("@@" + item + "@@", "data:image/svg+xml;base64," + base64.b64encode(data).decode("ascii"))
    assert "@@" not in page and "<script" not in page and "https://" not in page and "http://" not in page
    return page.encode("utf-8")


if __name__ == "__main__":
    with Path(sys.argv[1]).open("xb") as f:
        f.write(render())
