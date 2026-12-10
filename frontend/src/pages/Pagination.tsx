import { useEffect, useRef, useState } from "react";
import { api, message, type Page } from "../api/client";

export function usePagedList<T>(path: string, filters: Record<string, string> = {}) {
  const [page, setPage] = useState(1);
  const [revision, refresh] = useState(0);
  const [result, setResult] = useState<Page<T>>();
  const [error, setError] = useState("");
  const previousQuery = useRef("");
  const query = path + "?" + new URLSearchParams({ ...filters, page: String(page) });
  useEffect(() => {
    const controller = new AbortController();
    if (previousQuery.current !== query) setResult(undefined);
    previousQuery.current = query;
    setError("");
    api<Page<T>>(query, { signal: controller.signal })
      .then(data => {
        if (controller.signal.aborted) return;
        if (page > 1 && !data.items.length) setPage(page - 1);
        else setResult(data);
      })
      .catch(e => { if (!controller.signal.aborted) setError(message(e)); });
    return () => controller.abort();
  }, [query, page, revision]);
  return { page, setPage, result, error, reload: () => refresh(n => n + 1) };
}

export function Pagination({ page, more, change }: { page: number; more: boolean; change: (n: number) => void }) {
  return <div className="actions">
    {page > 1 && <button onClick={() => change(page - 1)}>Назад</button>}
    {more && <button onClick={() => change(page + 1)}>Дальше</button>}
  </div>;
}
