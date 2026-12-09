import { useEffect, useState } from "react";
import type { Page } from "../types";
import { errorMessage } from "../utils/errorMessage";

const PAGE_SIZE = 20;

type PageLoader<T> = (offset: number, limit: number) => Promise<Page<T>>;

export function usePagedList<T>(load: PageLoader<T>) {
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{
    load: PageLoader<T>;
    offset: number;
    revision: number;
    page?: Page<T>;
    error?: string;
  } | null>(null);

  useEffect(() => {
    let active = true;
    load(offset, PAGE_SIZE).then(
      page => { if (active) setResult({ load, offset, revision, page }); },
      error => { if (active) setResult({ load, offset, revision, error: errorMessage(error) }); },
    );
    return () => { active = false; };
  }, [load, offset, revision]);

  const current = result?.load === load && result.offset === offset && result.revision === revision ? result : null;
  return {
    page: current?.page,
    error: current?.error,
    loading: !current,
    pageNumber: offset / PAGE_SIZE + 1,
    previous: () => setOffset(value => Math.max(0, value - PAGE_SIZE)),
    next: () => setOffset(value => value + PAGE_SIZE),
    reload: () => setRevision(value => value + 1),
    reloadFirst: () => {
      setOffset(0);
      setRevision(value => value + 1);
    },
  };
}
