"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { apiFetch } from "@/lib/api";
import { useCart } from "@/lib/cart";
import { closeChat, openChat, useChat } from "@/lib/chat";
import { getMira } from "@/lib/mira/tracker";
import type { Intervention } from "@/lib/mira/types";
import type { AssistantReply } from "@/lib/types";

type ChatMessage = {
  from: "shopper" | "store";
  text: string;
};

const topics = ["Delivery time", "Shipping cost", "Returns", "Payment options", "Coupons"];

export default function ChatWidget() {
  const { open, invitation } = useChat();

  useEffect(() => {
    return getMira().onIntervention((intervention) => {
      if (intervention.channel === "host" && intervention.type === "HELP_CHAT") {
        getMira().reportOutcome(intervention, "INTERVENTION_SHOWN");
        openChat(intervention);
      }
    });
  }, []);

  return (
    <div className="fixed bottom-4 left-4 z-30 flex flex-col items-start gap-3">
      {open && <ChatPanel key={invitation?.intervention_id ?? "help"} invitation={invitation} />}
      {!open && (
        <button
          onClick={() => openChat()}
          className="rounded-full bg-gray-900 px-4 py-2.5 text-sm font-medium text-white shadow-lg hover:bg-gray-700"
        >
          Need help?
        </button>
      )}
    </div>
  );
}

function ChatPanel({ invitation }: { invitation: Intervention | null }) {
  const { cartValue } = useCart();
  const [messages, setMessages] = useState<ChatMessage[]>(() => [
    {
      from: "store",
      text: invitation ? `${invitation.title} ${invitation.message}` : "Hi! Ask me about delivery, shipping, returns, payments or coupons.",
    },
  ]);
  const [suggestions, setSuggestions] = useState(topics);
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const engaged = useRef(false);
  const transcript = useRef<HTMLDivElement>(null);

  useEffect(() => {
    transcript.current?.scrollTo({ top: transcript.current.scrollHeight });
  }, [messages]);

  async function ask(question: string) {
    const trimmed = question.trim();
    if (!trimmed || sending) {
      return;
    }
    if (invitation && !engaged.current) {
      getMira().reportOutcome(invitation, "INTERVENTION_CLICKED");
    }
    engaged.current = true;
    setMessages((current) => [...current, { from: "shopper", text: trimmed }]);
    setText("");
    setSending(true);
    try {
      const answer = await apiFetch<AssistantReply>("/api/v1/store/assistant", {
        method: "POST",
        body: JSON.stringify({ message: trimmed, cart_value: cartValue }),
      });
      setMessages((current) => [...current, { from: "store", text: answer.reply }]);
      setSuggestions(answer.suggestions);
    } catch (err) {
      const reason = err instanceof Error ? err.message : "Please try again.";
      setMessages((current) => [...current, { from: "store", text: `Sorry, I could not answer that. ${reason}` }]);
    } finally {
      setSending(false);
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    ask(text);
  }

  function handleClose() {
    if (invitation && !engaged.current) {
      getMira().reportOutcome(invitation, "INTERVENTION_DISMISSED");
    }
    closeChat();
  }

  return (
    <section
      role="dialog"
      aria-label="Store help chat"
      className="flex h-[26rem] w-80 max-w-[calc(100vw-2rem)] flex-col rounded-xl border border-gray-200 bg-white shadow-xl"
    >
      <header className="flex items-center justify-between border-b border-gray-200 px-4 py-3">
        <span className="font-semibold">MIRA Store help</span>
        <button onClick={handleClose} aria-label="Close chat" className="text-xl leading-none text-gray-400 hover:text-gray-700">
          ×
        </button>
      </header>
      <div ref={transcript} className="flex-1 space-y-2 overflow-y-auto px-4 py-3 text-sm">
        {messages.map((message, index) => (
          <p
            key={index}
            className={
              message.from === "store"
                ? "mr-8 rounded-lg bg-gray-100 px-3 py-2 text-gray-800"
                : "ml-8 rounded-lg bg-indigo-600 px-3 py-2 text-white"
            }
          >
            {message.text}
          </p>
        ))}
        {sending && <p className="text-xs text-gray-400">Typing...</p>}
      </div>
      <div className="flex flex-wrap gap-1.5 border-t border-gray-100 px-3 py-2">
        {suggestions.map((topic) => (
          <button
            key={topic}
            onClick={() => ask(topic)}
            disabled={sending}
            className="rounded-full border border-gray-300 px-2.5 py-1 text-xs hover:bg-gray-50 disabled:opacity-50"
          >
            {topic}
          </button>
        ))}
      </div>
      <form onSubmit={handleSubmit} className="flex gap-2 border-t border-gray-200 p-3">
        <input
          value={text}
          onChange={(event) => setText(event.target.value)}
          maxLength={200}
          placeholder="Ask a question"
          aria-label="Ask a question"
          className="min-w-0 flex-1 rounded-md border border-gray-300 px-3 py-1.5 text-sm"
        />
        <button
          type="submit"
          disabled={sending || !text.trim()}
          className="rounded-md bg-indigo-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-indigo-700 disabled:bg-gray-300"
        >
          Send
        </button>
      </form>
    </section>
  );
}
