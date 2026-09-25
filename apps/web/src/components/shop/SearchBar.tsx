"use client";

import { useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { getMira } from "@/lib/mira/tracker";

export default function SearchBar() {
  const searchParams = useSearchParams();
  const query = searchParams.get("q") ?? "";
  const category = searchParams.get("category") ?? "";

  return <SearchForm key={query} initialQuery={query} category={category} />;
}

type SearchFormProps = {
  initialQuery: string;
  category: string;
};

function SearchForm({ initialQuery, category }: SearchFormProps) {
  const router = useRouter();
  const [text, setText] = useState(initialQuery);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    const params = new URLSearchParams();
    const query = text.trim();
    if (query) {
      params.set("q", query);
      getMira().track("SEARCH", { metadata: { query } });
    }
    if (category) params.set("category", category);

    const queryString = params.toString();
    router.push(queryString ? `/?${queryString}` : "/");
  }

  return (
    <form onSubmit={handleSubmit} className="flex w-full max-w-md">
      <input
        type="search"
        value={text}
        onChange={(event) => setText(event.target.value)}
        maxLength={50}
        placeholder="Search products"
        aria-label="Search products"
        className="w-full rounded-l-lg border border-gray-300 px-3 py-2 text-sm outline-none focus:border-indigo-500"
      />
      <button
        type="submit"
        className="rounded-r-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
      >
        Search
      </button>
    </form>
  );
}
