import { useCallback, useState } from "react";
import type { HistoryApi, Rating } from "./api";

/** Keeps the ratings given in this window, because the list on screen can be older than they are. */
export function useRatings(api: HistoryApi) {
  const [ratings, setRatings] = useState<ReadonlyMap<number, Rating>>(
    new Map(),
  );

  const remember = useCallback((id: number, rating: Rating) => {
    setRatings((current) => new Map(current).set(id, rating));
  }, []);

  return {
    of: (id: number): Rating => ratings.get(id) ?? "",
    /** Learns the rating of an entry from the list, unless this window already changed it. */
    learn: (id: number, rating: Rating) => {
      if (!ratings.has(id)) {
        remember(id, rating);
      }
    },
    /** A refined result takes the place of the one that was rated. */
    forget: useCallback(
      (id: number) => {
        remember(id, "");
      },
      [remember],
    ),
    rate: async (id: number, rating: Rating) => {
      await api.rate(id, rating);
      remember(id, rating);
    },
  };
}
