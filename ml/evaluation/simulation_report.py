import argparse
import math
from pathlib import Path

import pandas as pd
from scipy.stats import binomtest, fisher_exact, norm

from evaluation.evaluate import write_json
from src.config import REPORTS_DIR
from src.db import connect, load_session_outcomes

Z_95 = float(norm.ppf(0.975))


def load_run(log_file):
    if not log_file.exists():
        raise SystemExit(f"{log_file} not found. Run the traffic simulator with --log-file first.")
    log = pd.read_csv(log_file)
    with connect() as conn:
        outcomes = pd.DataFrame(load_session_outcomes(conn, log["session_id"].tolist()))
    run = log.merge(outcomes, on="session_id")
    run["converted"] = run["status"] == "converted"
    run["intervened"] = run["interventions"] > 0
    run["planned_abandon"] = run["planned_outcome"] == "abandoned"
    run["group"] = run["is_holdout"].map({True: "holdout", False: "treated"})
    return run


def rate(values):
    return round(float(values.mean()), 4) if len(values) else None


def significant(value):
    return float(f"{value:.3g}")


def proportion(sessions):
    converted = int(sessions["converted"].sum())
    total = len(sessions)
    low, high = binomtest(converted, total).proportion_ci(method="wilson")
    return {
        "sessions": total,
        "converted": converted,
        "conversion_rate": round(converted / total, 4),
        "ci95": [round(float(low), 4), round(float(high), 4)],
    }


def compare(treated, holdout):
    converted_t, total_t = treated["converted"], treated["sessions"]
    converted_h, total_h = holdout["converted"], holdout["sessions"]
    rate_t, rate_h = converted_t / total_t, converted_h / total_h
    pooled = (converted_t + converted_h) / (total_t + total_h)
    pooled_error = math.sqrt(pooled * (1 - pooled) * (1 / total_t + 1 / total_h))
    z_score = (rate_t - rate_h) / pooled_error if pooled_error else 0.0
    error = math.sqrt(rate_t * (1 - rate_t) / total_t + rate_h * (1 - rate_h) / total_h)
    _, fisher_p = fisher_exact([[converted_t, total_t - converted_t], [converted_h, total_h - converted_h]])
    return {
        "difference": round(rate_t - rate_h, 4),
        "difference_ci95": [round(rate_t - rate_h - Z_95 * error, 4), round(rate_t - rate_h + Z_95 * error, 4)],
        "z_score": round(z_score, 3),
        "z_test_p_value": significant(2 * norm.sf(abs(z_score))),
        "fisher_p_value": significant(fisher_p),
    }


def group_results(sessions):
    groups = {name: proportion(group) for name, group in sessions.groupby("group")}
    if {"treated", "holdout"} <= groups.keys():
        groups["treated_vs_holdout"] = compare(groups["treated"], groups["holdout"])
    return groups


def summarize(run):
    finished = run[run["status"].isin(["converted", "abandoned"])]
    intervened = finished[finished["intervened"]]
    shown = intervened[~intervened["is_holdout"]]
    return {
        "sessions_logged": len(run),
        "sessions_finished": len(finished),
        "conversion_rate": rate(finished["converted"]),
        "sessions_with_intervention": rate(finished["intervened"]),
        "interventions_per_session": rate(finished["interventions"]),
        "intervened_planned_to_abandon": rate(intervened["planned_abandon"]),
        "planned_abandoners_reached": rate(finished.loc[finished["planned_abandon"], "intervened"]),
        "planned_buyers_reached": rate(finished.loc[~finished["planned_abandon"], "intervened"]),
        "click_rate": round(float(shown["clicked"].sum() / max(shown["interventions"].sum(), 1)), 4),
        "rescued_by_group": {
            name: int((group["planned_abandon"] & group["converted"]).sum()) for name, group in finished.groupby("group")
        },
        "all_sessions": group_results(finished),
        "sessions_with_intervention_decision": group_results(intervened),
        "personas": {
            persona: {
                "sessions": len(group),
                "conversion_rate": rate(group["converted"]),
                "sessions_with_intervention": rate(group["intervened"]),
            }
            for persona, group in finished.groupby("persona")
        },
    }


def print_summary(summary):
    print(f"Finished sessions: {summary['sessions_finished']} of {summary['sessions_logged']} logged")
    print(f"Sessions with an intervention decision: {summary['sessions_with_intervention']}")
    print(f"Of those, planned to abandon: {summary['intervened_planned_to_abandon']}")
    print(f"Planned abandoners reached: {summary['planned_abandoners_reached']}, planned buyers reached: {summary['planned_buyers_reached']}")
    for title in ("all_sessions", "sessions_with_intervention_decision"):
        print(f"\n{title}")
        for name, entry in summary[title].items():
            print(f"  {name}: {entry}")


def main():
    parser = argparse.ArgumentParser(description="Summarize one simulator run from the database")
    parser.add_argument("--log-file", type=Path, required=True)
    args = parser.parse_args()

    summary = summarize(load_run(args.log_file))
    report_file = REPORTS_DIR / f"{args.log_file.stem}.json"
    write_json(summary, report_file)
    print_summary(summary)
    print(f"\nSaved {report_file.relative_to(report_file.parents[2])}")


if __name__ == "__main__":
    main()
