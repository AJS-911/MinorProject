import { useEffect, useState } from "react";
import { apiFetch } from "./api";

type Fetcher = <T>(path: string) => Promise<T>;

type UseApiOptions = {
  fetcher?: Fetcher;
  refreshMs?: number;
};

type ApiResult<T> = {
  path: string;
  data: T | null;
  error: string;
};

export function useApi<T>(path: string | null, options: UseApiOptions = {}) {
  const { fetcher = apiFetch, refreshMs } = options;
  const [reloadCount, setReloadCount] = useState(0);
  const [result, setResult] = useState<ApiResult<T> | null>(null);

  useEffect(() => {
    if (path === null) {
      return;
    }

    let ignore = false;
    fetcher<T>(path)
      .then((data) => {
        if (!ignore) setResult({ path, data, error: "" });
      })
      .catch((err: Error) => {
        if (!ignore) setResult({ path, data: null, error: err.message });
      });

    return () => {
      ignore = true;
    };
  }, [path, reloadCount, fetcher]);

  useEffect(() => {
    if (!refreshMs || path === null) {
      return;
    }
    const timer = setInterval(() => setReloadCount((count) => count + 1), refreshMs);
    return () => clearInterval(timer);
  }, [refreshMs, path]);

  const current = result && result.path === path ? result : null;

  return {
    data: current?.data ?? null,
    error: current?.error ?? "",
    loading: path !== null && current === null,
    reload: () => {
      setResult(null);
      setReloadCount((count) => count + 1);
    },
  };
}
