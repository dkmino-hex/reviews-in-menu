import { useEffect, useState } from "react";
import { api, message, type Page } from "../api/client";

export function usePagedList<T>(path: string, filters: Record<string, string> = {}, externalRevision=0) {
  const [page, setPage] = useState(1);
  const [revision, refresh] = useState(0);
  const [response, setResult] = useState<{query:string;data:Page<T>}>();
  const [error, setError] = useState("");
  const query = path + "?" + new URLSearchParams({ ...filters, page: String(page) });
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    api<Page<T>>(query, { signal: controller.signal })
      .then(data => {
        if (controller.signal.aborted) return;
        if (page > 1 && !data.items.length) setPage(page - 1);
        else setResult({query,data});
      })
      .catch(e => { if (!controller.signal.aborted) setError(message(e)); });
    return () => controller.abort();
  }, [query, page, revision, externalRevision]);
  return { page, setPage, result:response?.query===query?response.data:undefined, error, reload: () => refresh(n => n + 1) };
}

export function Pagination({ page, more, change }: { page: number; more: boolean; change: (n: number) => void }) {
  return <div className="actions">
    {page > 1 && <button type="button" onClick={() => change(page - 1)}>Назад</button>}
    {more && <button type="button" onClick={() => change(page + 1)}>Дальше</button>}
  </div>;
}
