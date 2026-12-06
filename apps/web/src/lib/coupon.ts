import type { CouponOffer } from "./mira/types";

const STORAGE_KEY = "mira_coupon";

export function rememberCoupon(coupon: CouponOffer) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(coupon));
  } catch {
    console.warn("Could not keep the coupon in this browser");
  }
}

export function rememberedCouponCode(): string {
  try {
    const saved = JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? "null") as CouponOffer | null;
    return saved && new Date(saved.expires_at).getTime() > Date.now() ? saved.code : "";
  } catch {
    return "";
  }
}

export function forgetCoupon() {
  try {
    sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    console.warn("Could not clear the coupon in this browser");
  }
}
