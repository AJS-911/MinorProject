import { useSyncExternalStore } from "react";
import { getMira } from "./mira/tracker";
import type { MiraEventType } from "./mira/types";
import type { CartItem, CartProduct } from "./types";

const STORAGE_KEY = "mira_cart";
const MAX_QUANTITY = 10;
const emptyCart: CartItem[] = [];

let cartItems: CartItem[] | null = null;
const listeners = new Set<() => void>();

function readCart(): CartItem[] {
  if (cartItems === null) {
    try {
      const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "[]");
      cartItems = Array.isArray(saved) ? saved : [];
    } catch {
      cartItems = [];
    }
  }
  return cartItems;
}

function saveCart(items: CartItem[]) {
  cartItems = items;
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(items));
  } catch {
    console.warn("Could not save the cart in this browser");
  }
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function maxQuantityFor(stock: number): number {
  return Math.min(stock, MAX_QUANTITY);
}

export function cartTotals(items: CartItem[]) {
  return {
    itemCount: items.reduce((sum, item) => sum + item.quantity, 0),
    cartValue: items.reduce((sum, item) => sum + item.price * item.quantity, 0),
  };
}

export function currentCartTotals() {
  return cartTotals(readCart());
}

function trackCartChange(eventType: MiraEventType, productId: string, quantity: number, items: CartItem[]) {
  const { itemCount, cartValue } = cartTotals(items);
  getMira().track(eventType, {
    product_id: productId,
    metadata: { quantity, cart_items: itemCount, cart_value: cartValue },
  });
}

function addItem(product: CartProduct, quantity: number): boolean {
  const items = readCart();
  const existing = items.find((item) => item.product_id === product.product_id);
  const newQuantity = Math.min((existing?.quantity ?? 0) + quantity, maxQuantityFor(product.stock));

  if (newQuantity < 1 || newQuantity === existing?.quantity) {
    return false;
  }

  const updatedItems = existing
    ? items.map((item) => (item.product_id === product.product_id ? { ...item, quantity: newQuantity } : item))
    : [
        ...items,
        {
          product_id: product.product_id,
          name: product.name,
          category: product.category,
          price: product.price,
          stock: product.stock,
          quantity: newQuantity,
        },
      ];

  saveCart(updatedItems);
  trackCartChange("ADD_TO_CART", product.product_id, newQuantity, updatedItems);
  return true;
}

function updateQuantity(productId: string, quantity: number) {
  const items = readCart();
  const item = items.find((cartItem) => cartItem.product_id === productId);
  if (!item || quantity < 1 || quantity > maxQuantityFor(item.stock) || quantity === item.quantity) {
    return;
  }

  const updatedItems = items.map((cartItem) => (cartItem.product_id === productId ? { ...cartItem, quantity } : cartItem));
  saveCart(updatedItems);
  trackCartChange("CART_UPDATE", productId, quantity, updatedItems);
}

function removeItem(productId: string) {
  const updatedItems = readCart().filter((item) => item.product_id !== productId);
  saveCart(updatedItems);
  trackCartChange("REMOVE_FROM_CART", productId, 0, updatedItems);
}

function clearCart() {
  saveCart([]);
}

export function useCart() {
  const items = useSyncExternalStore(subscribe, readCart, () => emptyCart);
  return { items, ...cartTotals(items), addItem, updateQuantity, removeItem, clearCart };
}
