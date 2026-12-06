export type MiraEventType =
  | "SESSION_START"
  | "PAGE_VIEW"
  | "PRODUCT_VIEW"
  | "SEARCH"
  | "PRODUCT_CLICK"
  | "ADD_TO_CART"
  | "REMOVE_FROM_CART"
  | "CART_UPDATE"
  | "CHECKOUT_START"
  | "CHECKOUT_EXIT"
  | "PURCHASE"
  | "IDLE"
  | "SESSION_END"
  | "INTERVENTION_SHOWN"
  | "INTERVENTION_CLICKED"
  | "INTERVENTION_DISMISSED"
  | "EXIT_INTENT";

export type EventMetadata = Record<string, string | number | boolean>;

export type TrackFields = {
  page?: string;
  product_id?: string;
  metadata?: EventMetadata;
};

export type MiraEvent = TrackFields & {
  event_id: string;
  session_id: string;
  event_type: MiraEventType;
  timestamp: string;
};

export type InterventionType =
  | "HELP_CHAT"
  | "COUPON"
  | "SAVE_CART"
  | "ASSISTANCE"
  | "TRUST"
  | "CHEAPER_ALTERNATIVE"
  | "LOW_STOCK"
  | "PAY_LATER"
  | "FREE_SHIPPING_PROGRESS"
  | "SHIPPING_INFO"
  | "DELIVERY_ESTIMATE"
  | "SOCIAL_PROOF"
  | "RECOMMENDATION"
  | "REMINDER";

export type InterventionOutcome = "INTERVENTION_SHOWN" | "INTERVENTION_CLICKED" | "INTERVENTION_DISMISSED";

export type ProductCard = {
  product_id: string;
  name: string;
  category: string;
  price: number;
  stock: number;
};

export type CouponOffer = {
  code: string;
  percent: number;
  max_discount: number;
  min_cart: number;
  expires_at: string;
};

export type Intervention = {
  intervention_id: string;
  type: InterventionType;
  priority: "low" | "medium" | "high";
  channel: "popup" | "host";
  title: string;
  message: string;
  cta_label: string;
  cta_url: string;
  cta_action: "link" | "open_chat" | "save_cart";
  products: ProductCard[];
  coupon: CouponOffer | null;
};

export type BatchResponse = {
  accepted: number;
  duplicates: number;
  intervention: Intervention | null;
};

export type StoredSession = {
  session_id: string;
  token: string;
  expires_at: string;
};
