export const NO_ACTION = "NONE";

export const actionDetails: Record<string, { label: string; description: string }> = {
  HELP_CHAT: { label: "Help chat", description: "Opens a chat that offers to answer questions. Used at checkout." },
  COUPON: { label: "Coupon", description: "Gives a single-use discount code, within the daily coupon budget." },
  SAVE_CART: { label: "Save cart", description: "Lets the shopper save the cart and, with consent, get the link by email." },
  ASSISTANCE: { label: "Checkout or compare help", description: "Helps finish the checkout, or compares the products viewed." },
  TRUST: { label: "Payment and returns", description: "Shows payment options, the returns policy and tax information." },
  CHEAPER_ALTERNATIVE: { label: "Cheaper alternative", description: "Suggests a similar product in stock for at least 20% less." },
  LOW_STOCK: { label: "Low stock", description: "Says how many are left, only when the real stock is 10 or less." },
  PAY_LATER: { label: "Pay later or EMI", description: "Shows your EMI message when the cart is above the minimum." },
  FREE_SHIPPING_PROGRESS: { label: "Free shipping progress", description: "Says how much more unlocks free shipping and offers add-ons." },
  SHIPPING_INFO: { label: "Free shipping unlocked", description: "Says that this order already ships free." },
  DELIVERY_ESTIMATE: { label: "Delivery date", description: "Shows the order-by time and the delivery dates." },
  SOCIAL_PROOF: { label: "Popular product", description: "Says how many carts a product was added to this week (3 or more)." },
  RECOMMENDATION: { label: "Recommendations", description: "Links to products similar to the one viewed last." },
  REMINDER: { label: "Cart reminder", description: "Reminds the shopper that items are still in the cart." },
  NONE: {
    label: "Show nothing",
    description: "Lets a random test or the learning mode show nothing, so it learns where a popup does more harm than good. Fixed rules never use it.",
  },
};

export function actionLabel(type: string): string {
  return actionDetails[type]?.label ?? type;
}
