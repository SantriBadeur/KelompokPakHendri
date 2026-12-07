"""CLI lima uji kualitas data. Exit code 1 bila ada uji gagal."""
import json
import sys

from transform.dq import DQError, run_dq
from transform.lake import Lake

if __name__ == "__main__":
    try:
        print(json.dumps(run_dq(Lake.from_env()), indent=2, default=str))
    except DQError as exc:
        print(f"DQ GAGAL: {exc}", file=sys.stderr)
        report = Lake.from_env().read_bytes("_dq/dq_results.json").decode()
        print(report)
        sys.exit(1)
