"use client";

import { useState } from "react";
import ModelMetricsTable from "./ModelMetricsTable";
import Panel from "./Panel";
import { adminSend } from "@/lib/adminAuth";
import type { ModelInfo, ModelServing, ModelVersion } from "@/lib/adminTypes";
import { formatDateTime, formatPercent } from "@/lib/format";

type SiteModelsPanelProps = {
  siteId: string;
  info: ModelInfo;
  onChanged: () => void;
};

function deployedCandidate(model: ModelVersion) {
  const family = model.algorithm === "xgboost_finetuned" ? "finetuned" : "scratch";
  return model.calibration ? `${family}_calibrated` : family;
}

function status(version: string, serving: ModelServing) {
  if (version === serving.active) return "serving";
  if (version === serving.challenger) return `challenger, ${serving.challenger_percent}% of new sessions`;
  return "";
}

export default function SiteModelsPanel({ siteId, info, onChanged }: SiteModelsPanelProps) {
  const siteModels = info.versions.filter((version) => version.site_id === siteId);
  const baseModel = info.versions.find((version) => version.is_active && version.site_id === "");
  const [percent, setPercent] = useState(20);
  const [error, setError] = useState("");

  async function assign(serving: ModelServing) {
    try {
      await adminSend("PUT", `/api/v1/admin/sites/${siteId}/models`, serving);
      setError("");
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not change the model");
    }
  }

  const serving = info.serving;
  const activeName = serving.active || `base model (${baseModel?.version ?? info.mode})`;

  return (
    <div className="space-y-6">
      <Panel title="Model for this site">
        <p className="text-sm">
          Serving <span className="font-mono font-semibold">{activeName}</span>
          {serving.challenger && (
            <>
              {" "}with challenger <span className="font-mono font-semibold">{serving.challenger}</span> on{" "}
              {serving.challenger_percent}% of new sessions
            </>
          )}
          .
        </p>
        <div className="mt-3 flex flex-wrap items-center gap-3 text-sm">
          {serving.active && (
            <button onClick={() => assign({ active: "", challenger: "", challenger_percent: 0 })} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
              Roll back to the base model
            </button>
          )}
          {serving.challenger && (
            <button onClick={() => assign({ ...serving, challenger: "", challenger_percent: 0 })} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
              Stop the challenger
            </button>
          )}
          <label className="flex items-center gap-2">
            Challenger share
            <input
              type="number"
              min={1}
              max={50}
              value={percent}
              onChange={(event) => setPercent(Number(event.target.value))}
              className="w-20 rounded-md border border-gray-300 px-2 py-1"
            />
            %
          </label>
        </div>
        {error && <p className="mt-2 text-sm text-red-600">{error}</p>}

        {siteModels.length === 0 ? (
          <p className="mt-4 text-sm text-gray-500">
            No fine-tuned models for this site yet. Run <span className="font-mono">python -m sites.finetune --site {siteId} --register</span> in ml/.
          </p>
        ) : (
          <table className="mt-4 w-full text-left text-sm">
            <thead className="text-gray-500">
              <tr>
                <th className="py-2 pr-4 font-medium">Version</th>
                <th className="py-2 pr-4 font-medium">Trained</th>
                <th className="py-2 pr-4 font-medium">Test ROC-AUC / PR-AUC</th>
                <th className="py-2 pr-4 font-medium">Thresholds</th>
                <th className="py-2 pr-4 font-medium">Status</th>
                <th className="py-2 pr-4 font-medium" />
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {siteModels.map((model) => (
                <ModelRow key={model.version} model={model} serving={serving} percent={percent} onAssign={assign} />
              ))}
            </tbody>
          </table>
        )}
      </Panel>

      {info.rollout.length > 0 && (
        <Panel title="Sessions by model (last 7 days)">
          <table className="w-full text-left text-sm">
            <thead className="text-gray-500">
              <tr>
                <th className="py-2 pr-4 font-medium">Model</th>
                <th className="py-2 pr-4 font-medium">Sessions</th>
                <th className="py-2 pr-4 font-medium">Bought</th>
                <th className="py-2 pr-4 font-medium">Abandoned</th>
                <th className="py-2 pr-4 font-medium">Conversion</th>
                <th className="py-2 pr-4 font-medium">Mean risk</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {info.rollout.map((row) => (
                <tr key={row.model}>
                  <td className="py-2 pr-4 font-mono text-xs">{row.model}</td>
                  <td className="py-2 pr-4">{row.sessions}</td>
                  <td className="py-2 pr-4">{row.converted}</td>
                  <td className="py-2 pr-4">{row.abandoned}</td>
                  <td className="py-2 pr-4">{formatPercent(row.converted / Math.max(row.converted + row.abandoned, 1))}</td>
                  <td className="py-2 pr-4">{row.mean_risk.toFixed(2)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      )}

      {siteModels.map((model) => (
        <Panel key={`metrics-${model.version}`} title={`How ${model.version} was chosen (site's own sessions)`}>
          <ModelMetricsTable candidates={model.metrics.candidates} activeAlgorithm={deployedCandidate(model)} />
          {model.calibration && (
            <p className="mt-3 text-xs text-gray-500">
              Platt calibration a = {model.calibration.a.toFixed(3)}, b = {model.calibration.b.toFixed(3)}; base model{" "}
              {model.base_version}.
            </p>
          )}
        </Panel>
      ))}
    </div>
  );
}

type ModelRowProps = {
  model: ModelVersion;
  serving: ModelServing;
  percent: number;
  onAssign: (serving: ModelServing) => void;
};

function ModelRow({ model, serving, percent, onAssign }: ModelRowProps) {
  const isActive = model.version === serving.active;
  const isChallenger = model.version === serving.challenger;
  const thresholds = model.thresholds;

  return (
    <tr className="align-top">
      <td className="py-2 pr-4 font-mono text-xs">{model.version}</td>
      <td className="py-2 pr-4">{formatDateTime(model.trained_at)}</td>
      <td className="py-2 pr-4">
        {model.metrics.test.roc_auc.toFixed(3)} / {model.metrics.test.pr_auc.toFixed(3)}
      </td>
      <td className="py-2 pr-4">{thresholds ? `${thresholds.low} / ${thresholds.medium} / ${thresholds.high}` : "global"}</td>
      <td className="py-2 pr-4">{status(model.version, serving)}</td>
      <td className="space-x-2 py-2 pr-4 whitespace-nowrap">
        {!isActive && (
          <button
            onClick={() => onAssign({ active: model.version, challenger: isChallenger ? "" : serving.challenger, challenger_percent: isChallenger ? 0 : serving.challenger_percent })}
            className="rounded-md bg-indigo-600 px-2.5 py-1 text-xs text-white hover:bg-indigo-700"
          >
            Serve
          </button>
        )}
        {!isActive && !isChallenger && (
          <button
            onClick={() => onAssign({ active: serving.active, challenger: model.version, challenger_percent: percent })}
            className="rounded-md border border-gray-300 px-2.5 py-1 text-xs hover:bg-gray-50"
          >
            Test on {percent}%
          </button>
        )}
      </td>
    </tr>
  );
}
