import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useDebouncedValue } from "./useDebouncedValue";

// Mengelola filter daftar (status + pencarian ter-debounce + reset) yang tersinkron dengan query string URL.
export function useListParams(debounceMs = 300) {
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const q = params.get("q") ?? "";

  function setParam(key: string, value: string | null) {
    const next = new URLSearchParams(params);
    if (!value) next.delete(key);
    else next.set(key, value);
    setParams(next, { replace: true });
  }

  const [qInput, setQInput] = useState(q);
  const debouncedQ = useDebouncedValue(qInput, debounceMs);

  useEffect(() => {
    if (debouncedQ.trim() !== q) setParam("q", debouncedQ.trim());
    // eslint-disable-next-line react-hooks/exhaustive-deps -- hanya bereaksi pada nilai yang sudah di-debounce
  }, [debouncedQ]);

  function reset() {
    setQInput("");
    setParams(new URLSearchParams(), { replace: true });
  }

  return { params, status, q, qInput, setQInput, setParam, reset };
}
