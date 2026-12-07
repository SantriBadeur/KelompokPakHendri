"""Pipeline medallion Kantin Kampus."""
from .lake import Lake


def run_all(lake: Lake | None = None) -> dict:
    from .dq import run_dq
    from .gold import run_gold
    from .ml import run_ml
    from .silver import run_silver

    lake = lake or Lake.from_env()
    result = {"silver": run_silver(lake)}
    result["dq"] = run_dq(lake)["passed"]
    result["gold"] = run_gold(lake)
    result["ml"] = run_ml(lake)
    return result
