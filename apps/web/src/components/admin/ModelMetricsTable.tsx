import type { ModelMetrics } from "@/lib/adminTypes";

type ModelMetricsTableProps = {
  candidates: Record<string, { validation: ModelMetrics; test: ModelMetrics }>;
  activeAlgorithm: string;
};

const columns: { key: keyof Omit<ModelMetrics, "confusion_matrix">; label: string }[] = [
  { key: "roc_auc", label: "ROC-AUC" },
  { key: "pr_auc", label: "PR-AUC" },
  { key: "precision", label: "Precision" },
  { key: "recall", label: "Recall" },
  { key: "f1", label: "F1" },
];

export default function ModelMetricsTable({ candidates, activeAlgorithm }: ModelMetricsTableProps) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <thead className="text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">Model</th>
            <th className="py-2 pr-4 font-medium">Split</th>
            {columns.map((column) => (
              <th key={column.key} className="py-2 pr-4 font-medium">
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {Object.entries(candidates).flatMap(([name, splits]) =>
            (["validation", "test"] as const).map((split) => (
              <tr key={`${name}-${split}`} className={name === activeAlgorithm ? "bg-indigo-50" : ""}>
                <td className="py-2 pr-4 font-medium">
                  {name}
                  {name === activeAlgorithm && split === "validation" && (
                    <span className="ml-2 text-xs text-indigo-600">selected</span>
                  )}
                </td>
                <td className="py-2 pr-4 text-gray-500">{split}</td>
                {columns.map((column) => (
                  <td key={column.key} className="py-2 pr-4">
                    {splits[split][column.key].toFixed(3)}
                  </td>
                ))}
              </tr>
            )),
          )}
        </tbody>
      </table>
    </div>
  );
}
