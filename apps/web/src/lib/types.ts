export type Product = {
  product_id: string;
  name: string;
  category: string;
  price: number;
  description: string;
  rating: number;
  stock: number;
};

export type Category = {
  name: string;
  count: number;
};

export type StoreSettings = {
  currency: string;
  free_shipping_threshold: number;
  shipping_fee: number;
  return_days: number;
  emi_min_cart: number;
  payment_methods: PaymentMethod[];
  prices_include_tax: boolean;
};

export type DeliveryEstimate = {
  order_within_minutes: number;
  earliest: string;
  latest: string;
  label: string;
};

export type CartProduct = Pick<Product, "product_id" | "name" | "category" | "price" | "stock">;

export type CartItem = {
  product_id: string;
  name: string;
  category: string;
  price: number;
  stock: number;
  quantity: number;
};

export type PaymentMethod = "cod" | "upi" | "card" | "emi";

export type Order = {
  order_id: string;
  items: CartItem[];
  subtotal: number;
  shipping: number;
  discount: number;
  total: number;
  payment_method: PaymentMethod;
  coupon_code: string;
  created_at: string;
};

export type SavedCart = {
  token: string;
  items: CartItem[];
  cart_value: number;
  expires_at: string;
};

export type AssistantReply = {
  reply: string;
  suggestions: string[];
};
