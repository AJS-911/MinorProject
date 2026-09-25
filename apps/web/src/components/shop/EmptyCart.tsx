import Link from "next/link";

export default function EmptyCart() {
  return (
    <div className="rounded-xl border border-gray-200 bg-white p-10 text-center">
      <p className="text-lg font-medium">Your cart is empty</p>
      <Link href="/" className="mt-4 inline-block rounded-lg bg-indigo-600 px-4 py-2 text-white hover:bg-indigo-700">
        Continue shopping
      </Link>
    </div>
  );
}
