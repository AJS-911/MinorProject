import { createHmac, timingSafeEqual } from "node:crypto";
import nodemailer from "nodemailer";
import { formatPrice } from "@/lib/format";

const TOLERANCE_SECONDS = 300;
const REMEMBERED_DELIVERIES = 500;
const handledDeliveries = new Set<string>();

type SavedCartItem = {
  name: string;
  quantity: number;
  price: number;
};

type Envelope = {
  delivery_id: string;
  event: string;
  data: {
    email?: string;
    restore_path?: string;
    items?: SavedCartItem[];
    cart_value?: number;
    saved_cart?: { email?: string; restore_path: string };
  };
};

type Email = {
  to: string;
  subject: string;
  text: string;
};

function validSignature(secret: string, header: string | null, body: string): boolean {
  const match = header?.match(/^t=(\d+),v1=([a-f0-9]{64})$/);
  if (!match) {
    return false;
  }
  const [, timestamp, signature] = match;
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > TOLERANCE_SECONDS) {
    return false;
  }
  const expected = createHmac("sha256", secret).update(`${timestamp}.${body}`).digest("hex");
  return timingSafeEqual(Buffer.from(signature), Buffer.from(expected));
}

function recoveryEmail(envelope: Envelope, storeUrl: string): Email | null {
  const { data } = envelope;
  if (envelope.event === "cart.saved" && data.email && data.restore_path) {
    const lines = (data.items ?? []).map((item) => `- ${item.name} x ${item.quantity}: ${formatPrice(item.price * item.quantity)}`);
    return {
      to: data.email,
      subject: "Your saved cart at MIRA Store",
      text: [
        "Here is the cart you saved at MIRA Store:",
        "",
        ...lines,
        "",
        `Subtotal: ${formatPrice(data.cart_value ?? 0)}`,
        `Open your cart: ${new URL(data.restore_path, storeUrl)}`,
        "",
        "The link works for 7 days. You asked us to send it, and we will delete your email address after that.",
      ].join("\n"),
    };
  }
  if (envelope.event === "session.abandoned" && data.saved_cart?.email) {
    return {
      to: data.saved_cart.email,
      subject: "You left something in your cart",
      text: [
        `Your cart worth ${formatPrice(data.cart_value ?? 0)} is still waiting at MIRA Store.`,
        `Pick up where you left off: ${new URL(data.saved_cart.restore_path, storeUrl)}`,
        "",
        "This is the one reminder you agreed to. We will not email you about this cart again.",
      ].join("\n"),
    };
  }
  return null;
}

function remember(deliveryId: string) {
  handledDeliveries.add(deliveryId);
  if (handledDeliveries.size > REMEMBERED_DELIVERIES) {
    handledDeliveries.delete(handledDeliveries.values().next().value as string);
  }
}

export async function POST(request: Request) {
  const secret = process.env.MIRA_WEBHOOK_SECRET;
  if (!secret) {
    return Response.json({ error: "MIRA webhooks are not configured on this store" }, { status: 503 });
  }

  const body = await request.text();
  if (!validSignature(secret, request.headers.get("x-mira-signature"), body)) {
    return Response.json({ error: "invalid signature" }, { status: 401 });
  }

  const envelope = JSON.parse(body) as Envelope;
  if (handledDeliveries.has(envelope.delivery_id)) {
    return Response.json({ received: true, action: "already handled" });
  }

  const email = recoveryEmail(envelope, process.env.STORE_URL ?? new URL(request.url).origin);
  if (!email) {
    remember(envelope.delivery_id);
    return Response.json({ received: true, action: "nothing to send" });
  }
  if (!process.env.SMTP_URL) {
    remember(envelope.delivery_id);
    return Response.json({ received: true, action: "email is not configured" });
  }

  await nodemailer.createTransport(process.env.SMTP_URL).sendMail({
    from: process.env.MAIL_FROM ?? "MIRA Store <no-reply@localhost>",
    ...email,
  });
  remember(envelope.delivery_id);
  return Response.json({ received: true, action: "email sent" });
}
