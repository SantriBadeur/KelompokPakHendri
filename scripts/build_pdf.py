"""Render docs/laporan.md menjadi docs/laporan.pdf memakai Edge headless."""
from __future__ import annotations

import subprocess
import tempfile
from pathlib import Path

import markdown

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
MD = DOCS / "laporan.md"
HTML = DOCS / "_laporan.html"
PDF = DOCS / "laporan.pdf"
EDGE_CANDIDATES = [
    Path(r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"),
    Path(r"C:\Program Files\Microsoft\Edge\Application\msedge.exe"),
    Path(r"C:\Program Files\Google\Chrome\Application\chrome.exe"),
]

CSS = """
@page { size: A4; margin: 17mm 15mm 18mm 15mm; }
* { box-sizing: border-box; }
body { font-family: "Segoe UI", Arial, sans-serif; font-size: 10.5pt;
       line-height: 1.55; color: #1e293b; margin: 0; }
h1 { font-size: 22pt; color: #0f172a; margin: 0 0 4pt; line-height: 1.2; }
h2 { font-size: 14pt; color: #0b3b66; margin: 18pt 0 6pt;
     border-bottom: 1.5px solid #cbd5e1; padding-bottom: 3pt;
     page-break-after: avoid; }
h3 { font-size: 11.5pt; color: #0f172a; margin: 12pt 0 4pt; page-break-after: avoid; }
p { margin: 0 0 7pt; text-align: justify; }
ul, ol { margin: 0 0 8pt 18pt; padding: 0; }
li { margin-bottom: 2pt; }
table { width: 100%; border-collapse: collapse; margin: 8pt 0 10pt;
        font-size: 9.2pt; page-break-inside: avoid; }
th { background: #0b3b66; color: #fff; text-align: left; padding: 5pt 6pt; }
td { border: 1px solid #cbd5e1; padding: 4pt 6pt; vertical-align: top; }
tr:nth-child(even) td { background: #f1f5f9; }
code { font-family: Consolas, monospace; font-size: 9pt; background: #f1f5f9;
       padding: 1pt 3pt; border-radius: 3px; }
pre { background: #0f172a; color: #e2e8f0; padding: 8pt 10pt; border-radius: 5px;
      font-size: 8.8pt; line-height: 1.4; overflow-wrap: anywhere;
      white-space: pre-wrap; page-break-inside: avoid; }
pre code { background: transparent; color: inherit; padding: 0; }
img { max-width: 100%; height: auto; display: block; margin: 8pt auto;
      border: 1px solid #cbd5e1; border-radius: 4px; page-break-inside: avoid; }
blockquote { border-left: 4px solid #f59e0b; background: #fffbeb; margin: 8pt 0;
             padding: 6pt 10pt; color: #78350f; }
a { color: #0b5cad; text-decoration: none; }
hr { border: 0; border-top: 1px solid #cbd5e1; margin: 14pt 0; }
"""


def find_browser() -> Path:
    for path in EDGE_CANDIDATES:
        if path.exists():
            return path
    raise SystemExit("Edge/Chrome tidak ditemukan. Install Edge atau ubah EDGE_CANDIDATES.")


def render(md_path: Path, html_path: Path, pdf_path: Path, css: str) -> None:
    body = markdown.markdown(
        md_path.read_text(encoding="utf-8"),
        extensions=["tables", "fenced_code", "sane_lists", "attr_list"],
    )
    html_path.write_text(
        f"""<!doctype html>
<html lang="id"><head><meta charset="utf-8">
<title>{md_path.stem}</title><style>{css}</style></head>
<body>{body}</body></html>""",
        encoding="utf-8",
    )
    with tempfile.TemporaryDirectory(prefix="pdf-profile-") as profile:
        cmd = [
            str(find_browser()),
            "--headless=new",
            "--disable-gpu",
            "--no-pdf-header-footer",
            "--run-all-compositor-stages-before-draw",
            "--virtual-time-budget=15000",
            f"--user-data-dir={profile}",
            f"--print-to-pdf={pdf_path}",
            html_path.resolve().as_uri(),
        ]
        subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    if not pdf_path.exists() or pdf_path.stat().st_size < 10_000:
        raise SystemExit(f"PDF gagal dibuat: {pdf_path}")
    print(f"{pdf_path} ({pdf_path.stat().st_size:,} bytes)")


if __name__ == "__main__":
    render(MD, HTML, PDF, CSS)
