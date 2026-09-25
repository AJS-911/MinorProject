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
  | "INTERVENTION_DISMISSED";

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

export type InterventionType = "REMINDER" | "SHIPPING_INFO" | "RECOMMENDATION" | "ASSISTANCE";

export type Intervention = {
  intervention_id: string;
  type: InterventionType;
  priority: "low" | "medium" | "high";
  title: string;
  message: string;
  cta_label: string;
  cta_url: string;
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
