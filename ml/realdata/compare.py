import argparse
from pathlib import Path

import pandas as pd

from evaluation.evaluate import write_json
from realdata.rees46 import DATASET_FILE
from sites.finetune import rows_from_database
from src.config import REPORTS_DIR

REPORT_FILE = REPORTS_DIR / "real_vs_simulated.json"
TOTALS = {
    "session_duration_sec": "duration",
    "products_viewed": "products_viewed",
    "cart_additions": "cart_additions",
    "idle_count": "idle_periods",
    "search_count": "searches",
    "checkout_started": "checkout_started",
}


def session_totals(rows):
    last = rows.groupby("session_id").last()
    totals = last[list(TOTALS)].rename(columns=TOTALS)
    totals["abandoned"] = last["label"]
    totals["has_cart"] = totals["cart_additions"] > 0
    return totals


def describe(totals):
    carts = totals[totals["has_cart"]]
    return {
        "sessions": len(totals),
        "abandon_rate": round(float(totals["abandoned"].mean()), 3),
        "share_with_cart": round(float(totals["has_cart"].mean()), 3),
        "cart_abandon_rate": round(float(carts["abandoned"].mean()), 3) if len(carts) else None,
        "median_duration_sec": round(float(totals["duration"].median()), 1),
        "p90_duration_sec": round(float(totals["duration"].quantile(0.9)), 1),
        "mean_products_viewed": round(float(totals["products_viewed"].mean()), 2),
        "mean_idle_periods": round(float(totals["idle_periods"].mean()), 2),
        "mean_searches": round(float(totals["searches"].mean()), 2),
        "share_reaching_checkout": round(float(totals["checkout_started"].mean()), 3),
    }


def main():
    parser = argparse.ArgumentParser(description="Compare real REES46 sessions with the simulated sessions of one or more sites")
    parser.add_argument("--site", action="append", help="site to compare; repeat it for several sites (default demo)")
    parser.add_argument("--output", type=Path, default=REPORT_FILE)
    args = parser.parse_args()

    site_ids = args.site or ["demo"]
    report = {"rees46": describe(session_totals(pd.read_csv(DATASET_FILE)))}
    for site_id in site_ids:
        report[f"site_{site_id}"] = describe(session_totals(pd.DataFrame(rows_from_database(site_id))))
    write_json(report, args.output)

    width = max(map(len, site_ids)) + 2
    print(f"{'':<26}{'REES46':>12}" + "".join(f"{site_id:>{width}}" for site_id in site_ids))
    for key in report["rees46"]:
        print(f"{key:<26}{str(report['rees46'][key]):>12}"
              + "".join(f"{str(report[f'site_{site_id}'][key]):>{width}}" for site_id in site_ids))
    print(f"\nSaved {args.output}")


if __name__ == "__main__":
    main()
