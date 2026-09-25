import Image from "next/image";

const backgrounds: Record<string, string> = {
  electronics: "bg-sky-100",
  fashion: "bg-pink-100",
  home: "bg-amber-100",
  books: "bg-emerald-100",
  sports: "bg-orange-100",
};

type ProductImageProps = {
  category: string;
  name: string;
  className: string;
};

export default function ProductImage({ category, name, className }: ProductImageProps) {
  return (
    <div
      className={`flex items-center justify-center rounded-lg ${backgrounds[category] ?? "bg-gray-100"} ${className}`}
    >
      <Image
        src={`/images/categories/${category}.svg`}
        alt={name}
        width={96}
        height={96}
        className="h-1/2 w-1/2 object-contain"
      />
    </div>
  );
}
