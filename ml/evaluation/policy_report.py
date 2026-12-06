import argparse
import math
from pathlib import Path

import pandas as pd

from evaluation.evaluate import write_json
from evaluation.simulation_report import Z_95, compare, proportion
from src.config import REPORTS_DIR
from src.db import connect

REPORT_FILE = REPORTS_DIR / "policy_experiment.json"
MIN_SHOWN = 30
CURVE_PARTS = 3

SESSIONS_QUERY = (
    "SELECT s.session_id, s.status, s.started_at, s.is_holdout, "
    "EXISTS (SELECT 1 FROM interventions i WHERE i.session_id = s.session_id AND i.segment <> '') AS decided "
    "FROM sessions s WHERE s.session_id = ANY(%s)"
)
DECISIONS_QUERY = (
    "SELECT session_id, created_at, type, segment, eligible, propensity, holdout, shown "
    "FROM interventions WHERE session_id = ANY(%s) AND segment <> '' ORDER BY created_at"
)


def load_run(log_file):
    if not log_file.exists():
        raise SystemExit(f"{log_file} not found. Run evaluation.policy_experiment first.")
    log = pd.read_csv(log_file)
    session_ids = log["session_id"].tolist()
    with connect() as conn:
        sessions = pd.DataFrame(conn.execute(SESSIONS_QUERY, (session_ids,)).fetchall())
        decisions = pd.DataFrame(conn.execute(DECISIONS_QUERY, (session_ids,)).fetchall())

    sessions = log.merge(sessions, on="session_id")
    sessions = sessions[sessions["status"].isin(["converted", "abandoned"])].copy()
    sessions["converted"] = (sessions["status"] == "converted").astype(float)
    decisions = decisions.merge(sessions[["session_id", "converted"]], on="session_id")
    return sessions.sort_values("started_at").reset_index(drop=True), decisions.reset_index(drop=True)


def shown_treated(decisions):
    return decisions[~decisions["holdout"].astype(bool) & decisions["shown"].astype(bool)].copy()


def online_result(sessions):
    decided = sessions[sessions["decided"]].copy()
    decided["group"] = decided["is_holdout"].astype(bool).map({True: "holdout", False: "treated"})
    result = {
        "finished_sessions": len(sessions),
        "sessions_with_decision": len(decided),
        "conversion_all_sessions": round(float(sessions["converted"].mean()), 4),
    }
    groups = {name: proportion(group) for name, group in decided.groupby("group")}
    result.update(groups)
    if {"treated", "holdout"} <= groups.keys():
        result["treated_vs_holdout"] = compare(groups["treated"], groups["holdout"])
    return result


def uplift_table(decisions):
    rows = []
    for segment, group in decisions.groupby("segment"):
        holdout = group[group["holdout"].astype(bool)]
        base = float(holdout["converted"].mean()) if len(holdout) else None
        for action, treated in shown_treated(group).groupby("type"):
            if len(treated) < MIN_SHOWN:
                continue
            rate = float(treated["converted"].mean())
            row = {"segment": segment, "action": action, "shown": len(treated), "conversion": round(rate, 4),
                   "holdout_decisions": len(holdout), "holdout_conversion": None, "lift": None, "lift_ci95": None}
            if base is not None and len(holdout) >= MIN_SHOWN:
                error = math.sqrt(rate * (1 - rate) / len(treated) + base * (1 - base) / len(holdout))
                row.update({
                    "holdout_conversion": round(base, 4),
                    "lift": round(rate - base, 4),
                    "lift_ci95": [round(rate - base - Z_95 * error, 4), round(rate - base + Z_95 * error, 4)],
                })
            rows.append(row)
    return rows


def best_actions(decisions):
    best = {}
    for segment, group in shown_treated(decisions).groupby("segment"):
        rates = group.groupby("type")["converted"].agg(["mean", "size"])
        rates = rates[rates["size"] >= MIN_SHOWN]
        if len(rates) >= 2:
            best[segment] = rates["mean"].idxmax()
    return best


def best_action_share(part, best):
    known = part[part["segment"].map(lambda segment: segment in best)]
    offered = known[[best[segment] in eligible for segment, eligible in zip(known["segment"], known["eligible"])]]
    if offered.empty:
        return None
    chosen = [best[segment] == action for segment, action in zip(offered["segment"], offered["type"])]
    return round(sum(chosen) / len(chosen), 3)


def learning_curve(decisions, best):
    treated = shown_treated(decisions)
    size = len(treated) // CURVE_PARTS
    parts = [treated.iloc[number * size:(number + 1) * size] for number in range(CURVE_PARTS)]
    curve = {
        "conversion_by_part": [round(float(part["converted"].mean()), 4) for part in parts],
        "best_action_from_random_run": best,
        "best_action_share_by_part": [best_action_share(part, best) for part in parts],
        "segments": {},
    }
    for segment in sorted(treated["segment"].unique()):
        first = parts[0][parts[0]["segment"] == segment]["type"].value_counts(normalize=True)
        last = parts[-1][parts[-1]["segment"] == segment]["type"].value_counts(normalize=True)
        if len(first) and len(last):
            curve["segments"][segment] = {
                "first_part": {action: round(float(share), 3) for action, share in first.items()},
                "last_part": {action: round(float(share), 3) for action, share in last.items()},
            }
    return curve


def action_estimates(rows):
    estimates = {}
    for (segment, action), group in rows.groupby(["segment", "type"]):
        estimates[(segment, action)] = (group["converted"].sum() + 1) / (len(group) + 2)
    return estimates


def greedy_policy(estimates):
    def choose(row):
        scored = [(estimates.get((row["segment"], action), -1), -index, action) for index, action in enumerate(row["eligible"])]
        return max(scored)[2]
    return choose


def rules_policy(row):
    return row["eligible"][0]


def reward_model(rows):
    by_action = rows.groupby(["segment", "type"])["converted"].mean().to_dict()
    by_segment = rows.groupby("segment")["converted"].mean().to_dict()
    overall = float(rows["converted"].mean())

    def predict(segment, action):
        return by_action.get((segment, action), by_segment.get(segment, overall))
    return predict


def estimate(rows, choose, predict):
    target = rows.apply(choose, axis=1)
    weights = (target == rows["type"]).astype(float) / rows["propensity"]
    rewards = rows["converted"]
    direct = pd.Series([predict(segment, action) for segment, action in zip(rows["segment"], target)], index=rows.index)
    logged = pd.Series([predict(segment, action) for segment, action in zip(rows["segment"], rows["type"])], index=rows.index)
    return {
        "ips": float((weights * rewards).mean()),
        "snips": float((weights * rewards).sum() / weights.sum()) if weights.sum() else 0.0,
        "dm": float(direct.mean()),
        "dr": float((direct + weights * (rewards - logged)).mean()),
        "matched_rows": int((weights > 0).sum()),
    }


def cross_fitted(rows, make_policy):
    halves = [rows.iloc[::2], rows.iloc[1::2]]
    results = []
    for train, test in ((halves[0], halves[1]), (halves[1], halves[0])):
        results.append(estimate(test, make_policy(train), reward_model(train)))
    return {key: round(sum(result[key] for result in results) / 2, 4) for key in results[0]}


def off_policy(random_decisions, bandit_decisions):
    logged = shown_treated(random_decisions)
    bandit_estimates = action_estimates(shown_treated(bandit_decisions))
    return {
        "logged_rows": len(logged),
        "observed_random_policy": round(float(logged["converted"].mean()), 4),
        "random_policy": cross_fitted(logged, lambda train: lambda row: row["type"]),
        "rules_policy": cross_fitted(logged, lambda train: rules_policy),
        "greedy_from_random_logs": cross_fitted(logged, lambda train: greedy_policy(action_estimates(train))),
        "greedy_from_bandit_run": cross_fitted(logged, lambda train: greedy_policy(bandit_estimates)),
    }


def focus_curve(decisions, segment):
    treated = shown_treated(decisions)
    treated = treated[treated["segment"] == segment]
    size = len(treated) // CURVE_PARTS
    parts = [treated.iloc[number * size:(number + 1) * size] for number in range(CURVE_PARTS)]
    return {
        "segment": segment,
        "decisions": len(treated),
        "share_by_part": [{action: round(float(share), 3) for action, share in part["type"].value_counts(normalize=True).items()}
                          for part in parts],
        "conversion_by_action": {action: {"shown": len(group), "bought": round(float(group["converted"].mean()), 4)}
                                 for action, group in treated.groupby("type")},
        "conversion_by_part": [round(float(part["converted"].mean()), 4) for part in parts],
    }


def print_report(report):
    print("Online results (sessions with a decision)")
    for name, result in report["runs"].items():
        treated, holdout = result.get("treated", {}), result.get("holdout", {})
        line = f"  {name:<7} after a shown decision {result['conversion_after_shown_decision']} (n={result['shown_decisions']}); "
        line += f"sessions: treated {treated.get('conversion_rate')} (n={treated.get('sessions')})"
        line += f", holdout {holdout.get('conversion_rate')} (n={holdout.get('sessions')})"
        if "treated_vs_holdout" in result:
            difference = result["treated_vs_holdout"]
            line += f", lift {difference['difference']} CI {difference['difference_ci95']} p={difference['z_test_p_value']}"
        print(line)

    print("\nUplift by segment and action (random run)")
    for row in report["uplift_random_run"]:
        print(f"  {row['segment']:<16} {row['action']:<24} shown {row['shown']:>4}  bought {row['conversion']:.3f}"
              f"  holdout {row['holdout_conversion']}  lift {row['lift']} {row['lift_ci95']}")

    learning = report["bandit_learning"]
    print("\nBandit run: treated conversion by third:", learning["conversion_by_part"])
    print("Bandit run: share choosing the random run's best action (when offered), by third:",
          learning["best_action_share_by_part"])
    print("\nOff-policy estimates from the random run:")
    for name, value in report["off_policy"].items():
        print(f"  {name}: {value}")
    if "focused_bandit" in report:
        focus = report["focused_bandit"]
        print(f"\nFocused bandit run, {focus['segment']} ({focus['decisions']} shown decisions):")
        for number, shares in enumerate(focus["share_by_part"], start=1):
            print(f"  part {number}: {shares}")
        print(f"  purchases after each action: {focus['conversion_by_action']}")


def main():
    parser = argparse.ArgumentParser(description="Compare random, bandit and rules runs and replay policies offline")
    parser.add_argument("--random-log", type=Path, required=True)
    parser.add_argument("--bandit-log", type=Path, required=True)
    parser.add_argument("--rules-log", type=Path, required=True)
    parser.add_argument("--focus-log", type=Path, help="bandit run with only a few actions switched on")
    parser.add_argument("--focus-segment", default="cart/high")
    args = parser.parse_args()

    runs = {"random": load_run(args.random_log), "bandit": load_run(args.bandit_log), "rules": load_run(args.rules_log)}
    decisions = {name: run[1] for name, run in runs.items()}
    report = {
        "runs": {name: {**online_result(run[0]), "shown_decisions": len(shown_treated(run[1])),
                        "conversion_after_shown_decision": round(float(shown_treated(run[1])["converted"].mean()), 4)}
                 for name, run in runs.items()},
        "uplift_random_run": uplift_table(decisions["random"]),
        "bandit_learning": learning_curve(decisions["bandit"], best_actions(decisions["random"])),
        "off_policy": off_policy(decisions["random"], decisions["bandit"]),
    }
    if args.focus_log:
        focus_sessions, focus_decisions = load_run(args.focus_log)
        report["focused_bandit"] = {**focus_curve(focus_decisions, args.focus_segment),
                                    "session_results": online_result(focus_sessions)}
    write_json(report, REPORT_FILE)
    print_report(report)
    print(f"\nSaved {REPORT_FILE.relative_to(REPORT_FILE.parents[2])}")


if __name__ == "__main__":
    main()
