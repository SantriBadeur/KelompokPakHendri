"""Render docs/paper/paper.md menjadi paper.pdf bergaya dua kolom (preview IEEE)."""
from __future__ import annotations

import subprocess
import tempfile
from pathlib import Path

import markdown

ROOT = Path(__file__).resolve().parents[1]
PAPER = ROOT / "docs" / "paper"
MD = PAPER / "paper.md"
HTML = PAPER / "_paper.html"
PDF = PAPER / "paper.pdf"
EDGE_CANDIDATES = [
    Path(r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"),
    Path(r"C:\Program Files\Microsoft\Edge\Application\msedge.exe"),
    Path(r"C:\Program Files\Google\Chrome\Application\chrome.exe"),
]

CSS = """
@page { size: A4; margin: 16mm 14mm 16mm 14mm; }
* { box-sizing: border-box; }
body { margin: 0; font-family: "Times New Roman", Times, serif; font-size: 9.4pt;
       line-height: 1.32; color: #000; }
.paper { column-count: 2; column-gap: 7mm; text-align: justify; }
.title-block { column-span: all; text-align: center; margin-bottom: 12pt; }
.title-block h1 { font-size: 21pt; line-height: 1.15; margin: 0 0 8pt; font-weight: normal; }
.authors { font-size: 11pt; margin-bottom: 2pt; }
.affil { font-size: 9pt; font-style: italic; }
.abstract { font-size: 9pt; text-align: justify; margin: 10pt 14pt 0; line-height: 1.28; }
h2 { font-size: 9.6pt; font-variant: small-caps; font-weight: bold; margin: 11pt 0 4pt;
     page-break-after: avoid; }
h3 { font-size: 9.4pt; font-style: italic; font-weight: normal; margin: 8pt 0 3pt;
     page-break-after: avoid; }
p { margin: 0 0 4.5pt; orphans: 2; widows: 2; }
ul, ol { margin: 0 0 5pt 14pt; padding: 0; }
li { margin-bottom: 1.5pt; }
img { width: 100%; height: auto; display: block; margin: 6pt 0 2pt; }
table { width: 100%; border-collapse: collapse; margin: 5pt 0 2pt; font-size: 7.8pt;
        page-break-inside: avoid; }
th { border-top: 1.2pt solid #000; border-bottom: 0.6pt solid #000; padding: 2.5pt 3pt;
     text-align: left; font-weight: bold; }
td { border-bottom: 0.3pt solid #999; padding: 2pt 3pt; vertical-align: top; }
tr:last-child td { border-bottom: 1.2pt solid #000; }
.caption { font-size: 7.7pt; text-align: center; margin: 0 0 9pt; }
code { font-family: "Courier New", monospace; font-size: 8.2pt; }
a { color: #000; text-decoration: none; }
"""


def find_browser() -> Path:
    for path in EDGE_CANDIDATES:
        if path.exists():
            return path
    raise SystemExit("Edge/Chrome tidak ditemukan.")


def main() -> None:
    body = markdown.markdown(
        MD.read_text(encoding="utf-8"),
        extensions=["tables", "fenced_code", "sane_lists", "attr_list"],
    )
    HTML.write_text(
        f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<title>Kantin Kampus Data Pipeline</title><style>{CSS}</style></head>
<body><div class="paper">{body}</div></body></html>""",
        encoding="utf-8",
    )
    with tempfile.TemporaryDirectory(prefix="paper-profile-") as profile:
        subprocess.run(
            [
                str(find_browser()),
                "--headless=new",
                "--disable-gpu",
                "--no-pdf-header-footer",
                "--run-all-compositor-stages-before-draw",
                "--virtual-time-budget=15000",
                f"--user-data-dir={profile}",
                f"--print-to-pdf={PDF}",
                HTML.resolve().as_uri(),
            ],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE,
        )
    if not PDF.exists() or PDF.stat().st_size < 10_000:
        raise SystemExit(f"PDF gagal dibuat: {PDF}")
    print(f"{PDF} ({PDF.stat().st_size:,} bytes)")


if __name__ == "__main__":
    main()
