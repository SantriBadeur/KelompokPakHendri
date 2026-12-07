"""Membuat gambar placeholder untuk screenshot yang belum diambil kelompok."""
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt

DIR = Path(__file__).resolve().parents[1] / "docs" / "screenshots"
NAMES = [
    "node1", "node2", "node3", "app", "ingestion", "bronze", "silver", "gold",
    "airflow_dag", "dq_pass", "dq_fail", "dashboard", "anomaly", "minio_console",
    "three_nodes",
]

DIR.mkdir(parents=True, exist_ok=True)
for name in NAMES:
    path = DIR / f"{name}.png"
    if path.exists():
        print(f"skip {path.name} (sudah ada)")
        continue
    fig, ax = plt.subplots(figsize=(12, 6.75), dpi=110)
    ax.set_facecolor("#e2e8f0")
    ax.axis("off")
    ax.text(0.5, 0.62, "SCREENSHOT BELUM ADA", ha="center", va="center",
            fontsize=28, fontweight="bold", color="#334155")
    ax.text(0.5, 0.48, name, ha="center", va="center", fontsize=20, color="#475569")
    ax.text(0.5, 0.33, "Ganti file ini dengan bukti asli dari 3 node.\n"
                       "Lihat docs/EVIDENCE-CHECKLIST.md",
            ha="center", va="center", fontsize=13, color="#64748b", linespacing=1.6)
    ax.add_patch(plt.Rectangle((0.04, 0.04), 0.92, 0.92, fill=False,
                               edgecolor="#94a3b8", linewidth=2, linestyle="--"))
    fig.savefig(path, bbox_inches="tight", facecolor="#e2e8f0")
    plt.close(fig)
    print(f"placeholder {path}")
