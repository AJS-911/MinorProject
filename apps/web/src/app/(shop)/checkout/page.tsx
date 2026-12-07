"use client";

import { Suspense, useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import DeliveryNote from "@/components/shop/DeliveryNote";
import EmptyCart from "@/components/shop/EmptyCart";
import OrderSummary from "@/components/shop/OrderSummary";
import { useCart } from "@/lib/cart";
import { forgetCoupon, rememberedCouponCode } from "@/lib/coupon";
import { formatPrice, paymentMethodLabels } from "@/lib/format";
import { saveLastOrder } from "@/lib/lastOrder";
import { getMira } from "@/lib/mira/tracker";
import { cartLines, sessionPost } from "@/lib/storeApi";
import type { CartItem, Order, PaymentMethod, StoreSettings } from "@/lib/types";
import { useApi } from "@/lib/useApi";

type AppliedCoupon = {
  code: string;
  discount: number;
};

export default function CheckoutPage() {
  return (
    <Suspense fallback={<Loading />}>
      <Checkout />
    </Suspense>
  );
}

function Checkout() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { items, itemCount, cartValue, clearCart } = useCart();
  const { data: settings, loading, error, reload } = useApi<StoreSettings>("/api/v1/store/settings");
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod | null>(null);
  const [couponCode, setCouponCode] = useState(() => searchParams.get("coupon") ?? rememberedCouponCode());
  const [coupon, setCoupon] = useState<AppliedCoupon | null>(null);
  const [couponError, setCouponError] = useState("");
  const [orderError, setOrderError] = useState("");
  const [placingOrder, setPlacingOrder] = useState(false);
  const couponChecked = useRef(false);

  async function applyCoupon(code: string, subtotal: number) {
    const normalized = code.trim().toUpperCase();
    try {
      const result = await sessionPost<{ discount: number }>("/api/v1/coupons/check", { code: normalized, subtotal });
      setCoupon({ code: normalized, discount: result.discount });
      setCouponError("");
    } catch (err) {
      setCoupon(null);
      setCouponError(err instanceof Error ? err.message : "This coupon code is not valid");
    }
  }

  useEffect(() => {
    if (couponChecked.current || !couponCode || cartValue === 0) {
      return;
    }
    couponChecked.current = true;
    applyCoupon(couponCode, cartValue);
  }, [couponCode, cartValue]);

  if (placingOrder) return <Loading />;
  if (items.length === 0) return <EmptyCart />;
  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!settings) return null;

  function removeCoupon() {
    setCoupon(null);
    setCouponCode("");
    forgetCoupon();
  }

  async function placeOrder(method: PaymentMethod) {
    setPlacingOrder(true);
    setOrderError("");
    try {
      const order = await sessionPost<Order>("/api/v1/orders", {
        items: cartLines(items),
        payment_method: method,
        coupon_code: coupon?.code ?? "",
      });
      const mira = getMira();
      await mira.trackAndWait("PURCHASE", {
        metadata: { cart_items: itemCount, cart_value: cartValue, payment_method: method },
      });
      mira.endSession();
      saveLastOrder(order);
      forgetCoupon();
      clearCart();
      router.push("/order-success");
    } catch (err) {
      setOrderError(err instanceof Error ? err.message : "Could not place the order");
      setPlacingOrder(false);
    }
  }

  return (
    <div>
      <h1 className="mb-6 text-2xl font-bold">Checkout</h1>
      <div className="grid gap-8 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <ReviewItems items={items} />
          <CouponSection
            coupon={coupon}
            code={couponCode}
            error={couponError}
            onCodeChange={setCouponCode}
            onApply={() => applyCoupon(couponCode, cartValue)}
            onRemove={removeCoupon}
          />
          <PaymentMethods settings={settings} cartValue={cartValue} selected={paymentMethod} onSelect={setPaymentMethod} />
        </div>

        <OrderSummary subtotal={cartValue} discount={coupon?.discount ?? 0} settings={settings}>
          {orderError && <p className="mt-4 text-sm text-red-600">{orderError}</p>}
          <button
            onClick={() => paymentMethod && placeOrder(paymentMethod)}
            disabled={!paymentMethod}
            className="mt-5 w-full rounded-lg bg-indigo-600 py-2.5 font-medium text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:bg-gray-300"
          >
            Place order
          </button>
          {!paymentMethod && <p className="mt-2 text-center text-xs text-gray-500">Choose a payment method first.</p>}
        </OrderSummary>
      </div>
    </div>
  );
}

function ReviewItems({ items }: { items: CartItem[] }) {
  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5">
      <h2 className="text-lg font-semibold">Review your items</h2>
      <ul className="mt-3 divide-y divide-gray-100 text-sm">
        {items.map((item) => (
          <li key={item.product_id} className="flex justify-between py-2">
            <span>
              {item.name} × {item.quantity}
            </span>
            <span>{formatPrice(item.price * item.quantity)}</span>
          </li>
        ))}
      </ul>
      <DeliveryNote />
    </section>
  );
}

type CouponSectionProps = {
  coupon: AppliedCoupon | null;
  code: string;
  error: string;
  onCodeChange: (code: string) => void;
  onApply: () => void;
  onRemove: () => void;
};

function CouponSection({ coupon, code, error, onCodeChange, onApply, onRemove }: CouponSectionProps) {
  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply();
  }

  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5">
      <h2 className="text-lg font-semibold">Coupon</h2>
      {coupon ? (
        <div className="mt-3 flex items-center justify-between rounded-lg bg-green-50 px-3 py-2 text-sm text-green-800">
          <span>
            <span className="font-mono font-semibold">{coupon.code}</span> saves you {formatPrice(coupon.discount)}
          </span>
          <button onClick={onRemove} className="text-sm font-medium text-green-900 hover:underline">
            Remove
          </button>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="mt-3 flex gap-2">
          <input
            value={code}
            onChange={(event) => onCodeChange(event.target.value)}
            maxLength={20}
            placeholder="Coupon code"
            aria-label="Coupon code"
            className="min-w-0 flex-1 rounded-md border border-gray-300 px-3 py-2 font-mono text-sm uppercase"
          />
          <button
            type="submit"
            disabled={!code.trim()}
            className="rounded-md border border-indigo-600 px-4 py-2 text-sm font-medium text-indigo-600 hover:bg-indigo-50 disabled:border-gray-300 disabled:text-gray-400"
          >
            Apply
          </button>
        </form>
      )}
      {error && <p className="mt-2 text-sm text-red-600">{error}</p>}
    </section>
  );
}

type PaymentMethodsProps = {
  settings: StoreSettings;
  cartValue: number;
  selected: PaymentMethod | null;
  onSelect: (method: PaymentMethod) => void;
};

function PaymentMethods({ settings, cartValue, selected, onSelect }: PaymentMethodsProps) {
  const emiAvailable = cartValue >= settings.emi_min_cart;

  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5">
      <h2 className="text-lg font-semibold">Payment method</h2>
      <p className="mt-1 text-sm text-gray-500">This is a demo store, so no real payment is taken.</p>
      <div className="mt-4 space-y-2">
        {settings.payment_methods.map((method) => {
          const disabled = method === "emi" && !emiAvailable;
          return (
            <label
              key={method}
              className={`flex items-center gap-3 rounded-lg border border-gray-200 p-3 ${disabled ? "text-gray-400" : "cursor-pointer"}`}
            >
              <input
                type="radio"
                name="payment"
                value={method}
                disabled={disabled}
                checked={selected === method}
                onChange={() => onSelect(method)}
              />
              {paymentMethodLabels[method]}
              {disabled && <span className="text-xs">for orders of {formatPrice(settings.emi_min_cart)} or more</span>}
            </label>
          );
        })}
      </div>
    </section>
  );
}
