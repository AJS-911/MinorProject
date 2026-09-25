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
};

export type CartItem = {
  product_id: string;
  name: string;
  category: string;
  price: number;
  stock: number;
  quantity: number;
};

export type PaymentMethod = "cod" | "upi" | "card";

export type LastOrder = {
  reference: string;
  items: CartItem[];
  subtotal: number;
  shipping: number;
  total: number;
  payment_method: PaymentMethod;
  placed_at: string;
};
