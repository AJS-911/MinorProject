import { configureMira, miraConfig } from "./config";
import { getMira } from "./tracker";
import type { Intervention, InterventionOutcome, MiraEventType, TrackFields } from "./types";

type MiraApi = {
  track: (eventType: MiraEventType, fields?: TrackFields) => Promise<void>;
  onIntervention: (listener: (intervention: Intervention) => void) => () => void;
  reportOutcome: (intervention: Intervention, outcome: InterventionOutcome) => void;
};

declare global {
  interface Window {
    mira?: MiraApi;
  }
}

const POPUP_ID = "mira-intervention";
const CARD_STYLE =
  "position:fixed;right:16px;bottom:16px;z-index:2147483000;width:320px;max-width:calc(100vw - 32px);" +
  "background:#fff;color:#111827;border:1px solid #e5e7eb;border-radius:12px;box-shadow:0 12px 30px rgba(0,0,0,.18);" +
  "padding:16px;font:14px/1.45 system-ui,-apple-system,sans-serif";
const BUTTON_STYLE =
  "margin-top:12px;width:100%;padding:8px;border:0;border-radius:8px;background:#4f46e5;color:#fff;font-weight:600;cursor:pointer";
const prices = new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 0 });

function element(tag: string, style: string, text = "") {
  const node = document.createElement(tag);
  node.setAttribute("style", style);
  node.textContent = text;
  return node;
}

function showPopup(intervention: Intervention) {
  const mira = getMira();
  document.getElementById(POPUP_ID)?.remove();

  const card = element("div", CARD_STYLE);
  card.id = POPUP_ID;
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-label", intervention.title);

  const close = element("button", "float:right;border:0;background:none;font-size:20px;line-height:1;cursor:pointer;color:#9ca3af", "×");
  close.setAttribute("aria-label", "Close");
  close.addEventListener("click", () => {
    mira.reportOutcome(intervention, "INTERVENTION_DISMISSED");
    card.remove();
  });
  card.append(close, element("strong", "display:block;font-size:15px", intervention.title));
  card.append(element("p", "margin:6px 0 0;color:#4b5563", intervention.message));

  if (intervention.coupon) {
    card.append(element("p", "margin:10px 0 0;padding:6px 10px;border:1px dashed #a5b4fc;border-radius:8px;font-family:monospace;font-weight:700;color:#4338ca", intervention.coupon.code));
  }
  for (const product of intervention.products) {
    card.append(element("p", "margin:8px 0 0;font-size:13px", `${product.name} · ${prices.format(product.price)}`));
  }

  const action = element("button", BUTTON_STYLE, intervention.cta_label);
  action.addEventListener("click", () => {
    mira.reportOutcome(intervention, "INTERVENTION_CLICKED");
    card.remove();
    if (intervention.cta_action === "link") {
      window.location.assign(intervention.cta_url);
      return;
    }
    window.dispatchEvent(new CustomEvent("mira:action", { detail: intervention }));
  });
  card.append(action);

  document.body.append(card);
  mira.reportOutcome(intervention, "INTERVENTION_SHOWN");
}

function start() {
  const script = document.currentScript as HTMLScriptElement | null;
  configureMira({
    siteKey: script?.dataset.siteKey ?? miraConfig.siteKey,
    apiUrl: script?.dataset.api ?? miraConfig.apiUrl,
    idleSeconds: Number(script?.dataset.idleSeconds ?? miraConfig.idleSeconds),
  });

  const mira = getMira();
  mira.start();
  mira.onIntervention((intervention) => {
    window.dispatchEvent(new CustomEvent("mira:intervention", { detail: intervention }));
    if (intervention.channel === "popup") {
      showPopup(intervention);
    }
  });

  window.mira = {
    track: (eventType, fields) => mira.track(eventType, fields),
    onIntervention: (listener) => mira.onIntervention(listener),
    reportOutcome: (intervention, outcome) => mira.reportOutcome(intervention, outcome),
  };
  mira.track("PAGE_VIEW", { page: window.location.pathname });
  window.addEventListener("popstate", () => mira.track("PAGE_VIEW", { page: window.location.pathname }));
}

start();
