import { apiFetch } from "./api";
import { getMira } from "./mira/tracker";

export async function sessionPost<T>(path: string, body: unknown): Promise<T> {
  const token = await getMira().sessionToken();
  return apiFetch<T>(path, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
    body: JSON.stringify(body),
  });
}

export function cartLines(items: { product_id: string; quantity: number }[]) {
  return items.map((item) => ({ product_id: item.product_id, quantity: item.quantity }));
}
