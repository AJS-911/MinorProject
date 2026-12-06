import json

import numpy as np
import pandas as pd

from realdata.convert import IDLE_SECONDS, SESSION_GAP
from realdata.rees46 import DATASET_FILE
from simulator.personas import REAL_GAPS_FILE

ACTION_EVENTS = ["PRODUCT_VIEW", "ADD_TO_CART"]
LONGEST_GAP_SECONDS = 1200
QUANTILES = 100


def action_gaps(rows):
    actions = rows[rows["event_type"].isin(ACTION_EVENTS)].copy()
    actions["event_time"] = pd.to_datetime(actions["event_time"], utc=True)
    actions = actions.sort_values(["session_id", "event_time"])
    gaps = actions.groupby("session_id")["event_time"].diff().dt.total_seconds().dropna()
    return gaps[gaps <= SESSION_GAP.total_seconds()].clip(upper=LONGEST_GAP_SECONDS)


def main():
    if not DATASET_FILE.exists():
        raise SystemExit(f"{DATASET_FILE} not found. Run `python -m realdata.rees46` first.")
    rows = pd.read_csv(DATASET_FILE, usecols=["session_id", "event_type", "event_time"])
    gaps = action_gaps(rows)
    profile = {
        "source": "REES46 marketplace sessions from realdata.rees46: seconds between product views and cart additions",
        "sessions": int(rows["session_id"].nunique()),
        "gaps": len(gaps),
        "median_seconds": round(float(gaps.median()), 1),
        "share_over_idle": round(float((gaps > IDLE_SECONDS).mean()), 3),
        "longest_seconds": LONGEST_GAP_SECONDS,
        "quantiles": [round(float(value), 1) for value in np.quantile(gaps, np.linspace(0, 1, QUANTILES + 1))],
    }
    REAL_GAPS_FILE.write_text(json.dumps(profile, indent=2) + "\n")
    print(f"{profile['gaps']} gaps from {profile['sessions']} sessions: median {profile['median_seconds']}s, "
          f"{profile['share_over_idle']:.0%} longer than {IDLE_SECONDS}s")
    print(f"Saved {REAL_GAPS_FILE.relative_to(REAL_GAPS_FILE.parents[2])}")


if __name__ == "__main__":
    main()
