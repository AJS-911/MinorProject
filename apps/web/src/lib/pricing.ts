import type { StoreSettings } from "./types";

export function calculateShipping(cartValue: number, settings: StoreSettings): number {
  if (cartValue === 0 || cartValue >= settings.free_shipping_threshold) {
    return 0;
  }
  return settings.shipping_fee;
}
