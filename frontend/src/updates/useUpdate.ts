import { useCallback, useEffect, useState } from "react";
import type { Update, UpdatesApi } from "./api";

export function useUpdate(api: UpdatesApi): Update {
  const [update, setUpdate] = useState<Update>({ status: "idle" });
  const [attempt, setAttempt] = useState(0);

  const reload = useCallback(() => {
    setAttempt((current) => current + 1);
  }, []);

  useEffect(() => api.onChange(reload), [api, reload]);

  useEffect(() => {
    let active = true;
    api
      .state()
      .then((loaded) => {
        if (active) {
          setUpdate(loaded);
        }
      })
      // The last notice stays, because the app works without this one.
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, [api, attempt]);

  return update;
}
