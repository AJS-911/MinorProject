import argparse
import math
from itertools import combinations
from pathlib import Path

import numpy as np
import pandas as pd
from scipy.stats import norm

from evaluation.evaluate import write_json
from evaluation.simulation_report import Z_95, compare, proportion, significant
from simulator.personas import PERSONAS, response
from src.config import REPORTS_DIR
from src.db import connect

REPORT_FILE = REPORTS_DIR / "policy_experiment.json"
NO_ACTION = "NONE"
MIN_SHOWN = 30
PARTS = 3
BOOTSTRAP_SAMPLES = 2000
BOOTSTRAP_SEED = 7

SESSIONS_QUERY = (
    "SELECT s.session_id, s.status, s.started_at, s.is_holdout, "
    "EXISTS (SELECT 1 FROM interventions i WHERE i.session_id = s.session_id AND i.segment <> '') AS decided "
    "FROM sessions s WHERE s.session_id = ANY(%s)"
)
DECISIONS_QUERY = (
    "SELECT session_id, created_at, type, priority, segment, eligible, propensity, holdout, shown, risk_score, trigger_event "
    "FROM interventions WHERE session_id = ANY(%s) AND segment <> '' ORDER BY created_at"
)


def load_run(log_file):
    if not log_file.exists():
        raise SystemExit(f"{log_file} not found. Run evaluation.policy_experiment first.")
    log = pd.read_csv(log_file)
    log["number"] = range(1, len(log) + 1)
    session_ids = log["session_id"].tolist()
    with connect() as conn:
        sessions = pd.DataFrame(conn.execute(SESSIONS_QUERY, (session_ids,)).fetchall())
        decisions = pd.DataFrame(conn.execute(DECISIONS_QUERY, (session_ids,)).fetchall())

    sessions = log.merge(sessions, on="session_id")
    sessions = sessions[sessions["status"].isin(["converted", "abandoned"])].copy()
    sessions["converted"] = (sessions["status"] == "converted").astype(float)
    sessions["effect"] = sessions["converted"] - (sessions["planned_outcome"] == "converted").astype(float)
    columns = ["session_id", "number", "persona", "planned_outcome", "converted"]
    decisions = decisions.merge(sessions[columns], on="session_id")
    return sessions.sort_values("number").reset_index(drop=True), decisions.reset_index(drop=True)


def delivered(decisions):
    reached = decisions["shown"].astype(bool) | (decisions["type"] == NO_ACTION)
    return decisions[~decisions["holdout"].astype(bool) & reached].copy()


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


def per_hundred(values):
    return round(100 * float(np.mean(values)), 2) if len(values) else None


def simulation_effect(sessions):
    treated = sessions[~sessions["is_holdout"].astype(bool)]
    effect = treated["effect"]
    mean, error = float(effect.mean()), float(effect.std(ddof=1)) / math.sqrt(len(effect))
    return {
        "treated_sessions": len(treated),
        "added_per_100": per_hundred(effect > 0),
        "lost_per_100": per_hundred(effect < 0),
        "net_per_100": per_hundred(effect),
        "net_ci95": [round(100 * (mean - Z_95 * error), 2), round(100 * (mean + Z_95 * error), 2)],
        "net_by_persona": {persona: per_hundred(group["effect"]) for persona, group in treated.groupby("persona")},
    }


def action_value(persona, planned_outcome, priority, action):
    if action == NO_ACTION:
        return 0.0
    click, save = response(persona, action)
    if planned_outcome == "converted":
        return -(1 - click) * PERSONAS[persona]["annoyance"] if priority == "high" else 0.0
    return click * save


def options(row):
    return [action for action in row.eligible if action != NO_ACTION] + [NO_ACTION]


def with_values(decisions):
    rows = delivered(decisions)
    values = [{action: action_value(row.persona, row.planned_outcome, row.priority, action) for action in options(row)}
              for row in rows.itertuples()]
    rows["values"] = values
    rows["value"] = [value[action] for value, action in zip(values, rows["type"])]
    rows["ideal"] = [max(value.values()) for value in values]
    rows["harmful_to_show"] = [all(score < 0 for action, score in value.items() if action != NO_ACTION) for value in values]
    return rows


def situation_ranking(rows):
    scores = pd.DataFrame([(segment, action, score) for segment, value in zip(rows["segment"], rows["values"])
                           for action, score in value.items()], columns=["segment", "action", "value"])
    means = scores.groupby(["segment", "action"])["value"].mean().reset_index()
    return {segment: group.sort_values("value", ascending=False)["action"].tolist() for segment, group in means.groupby("segment")}


def best_in_situation(segment, value, ranking):
    return value[next(action for action in ranking[segment] if action in value)]


def oracle(rows, ranking):
    best = [best_in_situation(segment, value, ranking) for segment, value in zip(rows["segment"], rows["values"])]
    chosen, situation = rows["value"].mean(), float(np.mean(best))
    return {
        "delivered_decisions": len(rows),
        "chosen_per_100": per_hundred(rows["value"]),
        "best_per_situation_per_100": per_hundred(best),
        "ideal_per_100": per_hundred(rows["ideal"]),
        "share_of_situation_best": round(chosen / situation, 3) if situation else None,
        "harmful_to_show_share": round(float(rows["harmful_to_show"].mean()), 3),
        "nothing_chosen_share": round(float((rows["type"] == NO_ACTION).mean()), 3),
    }


def rule_following(rows):
    departed = rows["type"] != rows["eligible"].str[0]
    return {
        "follows_rules_share": round(float((~departed).mean()), 3),
        "preferred_other_share": round(float((departed & (rows["propensity"] > 0.5)).mean()), 3),
    }


def thirds(rows):
    ordered = rows.sort_values("created_at")
    size = len(ordered) // PARTS
    return [ordered.iloc[number * size:(number + 1) * size] for number in range(PARTS)]


def learning_by_third(rows):
    return [per_hundred(part["value"]) for part in thirds(rows)]


def choices_last_third(rows, ranking):
    last = thirds(rows)[-1]
    return {
        segment: {
            "decisions": len(group),
            "best_action": ranking[segment][0],
            "chosen": {action: round(float(share), 3) for action, share in group["type"].value_counts(normalize=True).head(3).items()},
        }
        for segment, group in last.groupby("segment")
    }


def paired(first, second, rng):
    columns = ["number", "effect", "is_holdout", "persona", "planned_outcome"]
    both = first[columns].merge(second[columns], on="number", suffixes=("_a", "_b"))
    same = (both["persona_a"] == both["persona_b"]) & (both["planned_outcome_a"] == both["planned_outcome_b"])
    both = both[~both["is_holdout_a"].astype(bool) & ~both["is_holdout_b"].astype(bool)]
    difference = (both["effect_a"] - both["effect_b"]).to_numpy()
    means = [difference[rng.integers(0, len(difference), len(difference))].mean() for _ in range(BOOTSTRAP_SAMPLES)]
    error = difference.std(ddof=1) / math.sqrt(len(difference))
    z_score = difference.mean() / error if error else 0.0
    return {
        "sessions": len(difference),
        "same_shoppers": round(float(same.mean()), 4),
        "net_difference_per_100": round(100 * float(difference.mean()), 2),
        "ci95": [round(100 * float(np.percentile(means, 2.5)), 2), round(100 * float(np.percentile(means, 97.5)), 2)],
        "p_value": significant(2 * norm.sf(abs(z_score))),
    }


def uplift_table(decisions):
    rows = []
    for segment, group in decisions.groupby("segment"):
        holdout = group[group["holdout"].astype(bool)]
        base = float(holdout["converted"].mean()) if len(holdout) else None
        for action, treated in delivered(group).groupby("type"):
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


def off_policy(logged_decisions, rules_decisions):
    logged = delivered(logged_decisions)
    return {
        "logged_rows": len(logged),
        "observed_logging_policy": round(float(logged["converted"].mean()), 4),
        "rules_policy": cross_fitted(logged, lambda train: rules_policy),
        "rules_policy_measured_online": round(float(delivered(rules_decisions)["converted"].mean()), 4),
        "greedy_from_logs": cross_fitted(logged, lambda train: greedy_policy(action_estimates(train))),
    }


def print_report(report):
    print("Exact effect in the simulation (per 100 treated sessions, from each shopper's planned outcome)")
    for name, run in report["runs"].items():
        effect, value, choices = run["simulation_effect"], run["oracle"], run["choices"]
        print(f"  {name:<16} net {effect['net_per_100']:+.2f} {effect['net_ci95']}  added {effect['added_per_100']:.2f}"
              f"  lost {effect['lost_per_100']:.2f}  | per 100 decisions: chosen {value['chosen_per_100']:.2f}"
              f", best per situation {value['best_per_situation_per_100']:.2f}, ideal {value['ideal_per_100']:.2f}"
              f", nothing chosen {value['nothing_chosen_share']:.0%}  | by third {run['learning_by_third']}"
              f"  | rules' choice {choices['follows_rules_share']:.1%}, preferred another {choices['preferred_other_share']:.1%}")
    print("\nPaired comparisons on the same shoppers (net per 100 sessions, first minus second)")
    for pair, result in report["paired"].items():
        print(f"  {pair:<36} {result['net_difference_per_100']:+.2f} {result['ci95']}  p={result['p_value']}"
              f"  sessions {result['sessions']}  same shoppers {result['same_shoppers']:.0%}")
    print("\nTreated vs holdout sessions")
    for name, run in report["runs"].items():
        if "treated_vs_holdout" in run["online"]:
            difference = run["online"]["treated_vs_holdout"]
            print(f"  {name:<16} {difference['difference']:+.4f} {difference['difference_ci95']} p={difference['z_test_p_value']}")
    print("\nOff-policy estimates from the logging run:")
    for name, value in report.get("off_policy", {}).items():
        print(f"  {name}: {value}")


def run_argument(text):
    name, _, path = text.partition("=")
    if not name or not path:
        raise argparse.ArgumentTypeError("use name=path, for example random=data/policy_random.csv")
    return name, Path(path)


def main():
    parser = argparse.ArgumentParser(description="Compare policy runs on the same simulated shoppers")
    parser.add_argument("--run", type=run_argument, action="append", required=True,
                        help="name=log file of a run; give one per policy")
    parser.add_argument("--logging-run", default="random", help="random run used for the uplift table and off-policy estimates")
    parser.add_argument("--rules-run", default="rules", help="rules run that checks the off-policy estimate")
    parser.add_argument("--output", type=Path, default=REPORT_FILE)
    args = parser.parse_args()

    runs = {name: load_run(path) for name, path in args.run}
    valued = {name: with_values(decisions) for name, (_, decisions) in runs.items()}
    ranking = situation_ranking(pd.concat(valued.values(), ignore_index=True))
    rng = np.random.default_rng(BOOTSTRAP_SEED)
    report = {
        "runs": {
            name: {
                "online": online_result(sessions),
                "simulation_effect": simulation_effect(sessions),
                "oracle": oracle(valued[name], ranking),
                "choices": rule_following(valued[name]),
                "learning_by_third": learning_by_third(valued[name]),
                "choices_last_third": choices_last_third(valued[name], ranking),
            }
            for name, (sessions, _) in runs.items()
        },
        "paired": {f"{first} vs {second}": paired(runs[first][0], runs[second][0], rng) for first, second in combinations(runs, 2)},
        "best_action_by_situation": {segment: actions[0] for segment, actions in ranking.items()},
    }
    if args.logging_run in runs:
        report["uplift_logging_run"] = uplift_table(runs[args.logging_run][1])
        if args.rules_run in runs:
            report["off_policy"] = off_policy(runs[args.logging_run][1], runs[args.rules_run][1])
    write_json(report, args.output)
    print_report(report)
    print(f"\nSaved {args.output}")


if __name__ == "__main__":
    main()
