import { useCallback, useEffect, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { HistoryApi, HistoryPage } from "./api";

/** Reads the history again whenever the revision changes. */
export function useHistory(api: HistoryApi, revision: number) {
  const [listed, setPage] = useState<HistoryPage | null>(null);
  const [deleted, setDeleted] = useState<ReadonlySet<number>>(new Set());
  // A read that began before a deletion can still bring the entry back.
  const page = listed && {
    ...listed,
    entries: listed.entries.filter(({ id }) => !deleted.has(id)),
  };
  const [failure, setFailure] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [attempt, setAttempt] = useState(0);

  const reload = useCallback(() => {
    setAttempt((current) => current + 1);
  }, []);

  useEffect(() => api.onChange(reload), [api, reload]);

  useEffect(() => {
    let isCurrent = true;
    api
      .list({ search })
      .then((read) => {
        if (isCurrent) {
          setPage(read);
          setFailure(null);
        }
      })
      .catch((error: unknown) => {
        if (isCurrent) {
          setFailure(errorMessage(error, "The history could not be read."));
        }
      });
    return () => {
      isCurrent = false;
    };
  }, [api, search, revision, attempt]);

  const change = async (action: () => Promise<void>, fallback: string) => {
    try {
      await action();
      setFailure(null);
    } catch (error) {
      setFailure(errorMessage(error, fallback));
    }
  };

  const showMore = () =>
    change(async () => {
      const before = listed?.entries.at(-1)?.id;
      if (!listed || before === undefined) {
        return;
      }
      const next = await api.list({ search, before });
      // A search or a new result can replace the list during this read.
      setPage((current) =>
        current === listed
          ? { ...next, entries: [...listed.entries, ...next.entries] }
          : current,
      );
    }, "The history could not be read.");

  const remove = (id: number) =>
    change(async () => {
      await api.delete(id);
      setDeleted((current) => new Set(current).add(id));
      if (page?.hasMore && page.entries.every((entry) => entry.id === id)) {
        reload();
      }
    }, "The entry could not be deleted. Try again.");

  const clear = () =>
    change(async () => {
      await api.clear();
      setPage({ entries: [], hasMore: false });
    }, "The history could not be deleted. Try again.");

  return { page, failure, search, setSearch, reload, showMore, remove, clear };
}
