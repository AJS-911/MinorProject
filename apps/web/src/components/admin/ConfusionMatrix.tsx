const labels = ["converted", "abandoned"];

export default function ConfusionMatrix({ matrix }: { matrix: number[][] }) {
  return (
    <div className="inline-grid grid-cols-[auto_auto_auto] gap-1 text-sm">
      <span />
      {labels.map((label) => (
        <span key={`predicted-${label}`} className="px-3 text-center text-xs text-gray-500">
          predicted {label}
        </span>
      ))}
      {matrix.map((row, rowIndex) => (
        <div key={labels[rowIndex]} className="contents">
          <span className="self-center pr-2 text-right text-xs text-gray-500">actual {labels[rowIndex]}</span>
          {row.map((count, columnIndex) => (
            <span
              key={labels[columnIndex]}
              className={`rounded-md px-6 py-4 text-center font-semibold ${
                rowIndex === columnIndex ? "bg-green-100 text-green-800" : "bg-red-50 text-red-700"
              }`}
            >
              {count}
            </span>
          ))}
        </div>
      ))}
    </div>
  );
}
