import type { PaymentMethod } from "./types";

const priceFormatter = new Intl.NumberFormat("en-IN", {
  style: "currency",
  currency: "INR",
  maximumFractionDigits: 0,
});

export function formatPrice(value: number): string {
  return priceFormatter.format(value);
}

export function formatCategory(name: string): string {
  return name.charAt(0).toUpperCase() + name.slice(1);
}

export const paymentMethodLabels: Record<PaymentMethod, string> = {
  cod: "Cash on Delivery",
  upi: "UPI (simulated)",
  card: "Card (simulated)",
};
