import { useCallback, useEffect, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Fallback, FallbacksApi } from "./api";

export function useFallbacks(api: FallbacksApi) {
  const [list, setList] = useState<readonly Fallback[] | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [isSaving, setIsSaving] = useState(false);
  const [attempt, setAttempt] = useState(0);

  const reload = useCallback(() => {
    setAttempt((current) => current + 1);
  }, []);

  useEffect(() => api.onChange(reload), [api, reload]);

  useEffect(() => {
    let active = true;
    api
      .list()
      .then((listed) => {
        if (active) {
          setList(listed);
          setFailure(null);
        }
      })
      .catch((error: unknown) => {
        if (active) {
          setFailure(
            errorMessage(error, "The fallback list could not be read."),
          );
        }
      });
    return () => {
      active = false;
    };
  }, [api, attempt]);

  /** Answers whether the list was saved. */
  const save = async (next: readonly Fallback[]): Promise<boolean> => {
    setIsSaving(true);
    try {
      await api.save(next);
      setList(next);
      setFailure(null);
      return true;
    } catch (error) {
      setFailure(errorMessage(error, "The fallback list could not be saved."));
      return false;
    } finally {
      setIsSaving(false);
    }
  };

  return { list, failure, isSaving, reload, save };
}
