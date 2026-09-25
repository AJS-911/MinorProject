import { useEffect, useState } from "react";
import { apiFetch } from "./api";

type ApiResult<T> = {
  key: string;
  data: T | null;
  error: string;
};

export function useApi<T>(path: string | null) {
  const [reloadCount, setReloadCount] = useState(0);
  const [result, setResult] = useState<ApiResult<T> | null>(null);
  const requestKey = path === null ? null : `${path}#${reloadCount}`;

  useEffect(() => {
    if (path === null || requestKey === null) {
      return;
    }

    let ignore = false;
    apiFetch<T>(path)
      .then((data) => {
        if (!ignore) setResult({ key: requestKey, data, error: "" });
      })
      .catch((err: Error) => {
        if (!ignore) setResult({ key: requestKey, data: null, error: err.message });
      });

    return () => {
      ignore = true;
    };
  }, [path, requestKey]);

  const current = result && result.key === requestKey ? result : null;

  return {
    data: current?.data ?? null,
    error: current?.error ?? "",
    loading: requestKey !== null && current === null,
    reload: () => setReloadCount((count) => count + 1),
  };
}
