"use client";

import { formatCategory } from "@/lib/format";
import type { Category } from "@/lib/types";
import { useApi } from "@/lib/useApi";

type CategoryFilterProps = {
  selected: string;
  onSelect: (category: string) => void;
};

export default function CategoryFilter({ selected, onSelect }: CategoryFilterProps) {
  const { data: categories, error, reload } = useApi<Category[]>("/api/v1/categories");

  if (error) {
    return (
      <p className="text-sm text-red-600">
        Categories could not be loaded.{" "}
        <button onClick={reload} className="underline">
          Retry
        </button>
      </p>
    );
  }

  const options = [{ name: "", label: "All" }, ...(categories ?? []).map((category) => ({
    name: category.name,
    label: `${formatCategory(category.name)} (${category.count})`,
  }))];

  return (
    <div className="flex flex-wrap gap-2">
      {options.map((option) => (
        <button
          key={option.name || "all"}
          onClick={() => onSelect(option.name)}
          className={`rounded-full border px-3 py-1 text-sm ${
            selected === option.name
              ? "border-indigo-600 bg-indigo-600 text-white"
              : "border-gray-300 bg-white hover:border-indigo-400"
          }`}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
