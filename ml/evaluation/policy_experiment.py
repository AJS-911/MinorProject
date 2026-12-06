import argparse
import time
from pathlib import Path

from simulator.simulate_traffic import TIMINGS, print_outcomes, simulate
from src.admin import admin_session, find_site, save_settings
from src.config import API_URL

SELECTIONS = ["random", "bandit", "rules"]


def prepare_site(api_url, site_id, selection, coupon_budget, only_actions, keep_learning):
    http = admin_session(api_url)
    site = find_site(http, api_url, site_id)
    settings = site["settings"]
    coupon = {**settings["coupon"], "daily_budget": coupon_budget}
    actions = {**settings["actions"], "NONE": True}
    if only_actions:
        actions = {name: name in only_actions for name in actions}
    save_settings(http, api_url, site, {**settings, "selection": selection, "demo_mode": False, "coupon": coupon,
                                        "actions": actions, "webhook_events": []})
    if not keep_learning:
        response = http.post(f"{api_url}/api/v1/admin/sites/{site_id}/learning/restart", timeout=10)
        response.raise_for_status()
    return site["site_key"]


def main():
    parser = argparse.ArgumentParser(description="Run simulated shoppers against one selection mode of a site")
    parser.add_argument("--selection", choices=SELECTIONS, required=True)
    parser.add_argument("--sessions", type=int, default=3000)
    parser.add_argument("--seed", type=int, required=True,
                        help="the same seed gives every run the same shoppers, so runs can be compared session by session")
    parser.add_argument("--delay", type=float, default=0.2)
    parser.add_argument("--timing", choices=TIMINGS, default="simple")
    parser.add_argument("--keep-learning", action="store_true",
                        help="keep what the site learned so far, for example from a random test, instead of starting again")
    parser.add_argument("--coupon-budget", type=int, default=10_000_000,
                        help="daily coupon budget during the run, so coupons stay available in every run")
    parser.add_argument("--actions", default="", help="comma-separated actions to switch on; empty keeps the site's actions")
    parser.add_argument("--site", default="demo")
    parser.add_argument("--api-url", default=API_URL)
    parser.add_argument("--log-file", type=Path, required=True)
    args = parser.parse_args()

    if args.log_file.exists():
        raise SystemExit(f"{args.log_file} already exists; each run needs its own log file.")
    only_actions = [name for name in args.actions.split(",") if name]
    site_key = prepare_site(args.api_url, args.site, args.selection, args.coupon_budget, only_actions, args.keep_learning)
    learning = "keeps what it learned before" if args.keep_learning else "learns from this run only"
    print(f"Site {args.site} now uses {args.selection} selection and {learning}.")

    started = time.time()
    outcomes = simulate(args.sessions, args.seed, args.api_url, args.log_file, site_key, args.delay, args.timing)
    print_outcomes(outcomes)
    print(f"\nDone in {time.time() - started:.0f}s. Wait about 3 minutes before the policy report.")


if __name__ == "__main__":
    main()
