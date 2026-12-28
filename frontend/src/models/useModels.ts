import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { ModelList, ModelsApi } from "./api";

interface Options {
  provider: string;
  /** The state of the connection. A change reads the models again. */
  status: string;
  /** The models could not be read. Keep the same function between renders. */
  onFailure: () => void;
}

/** Holds the models of one provider. Mount it again for another one. */
export function useModels(
  api: ModelsApi,
  { provider, status, onFailure }: Options,
) {
  const [list, setList] = useState<ModelList | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [failure, setFailure] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [statusRead, setStatusRead] = useState(status);
  const saved = useRef("");
  const saves = useRef({ started: 0, running: 0, last: Promise.resolve() });

  if (statusRead !== status) {
    setStatusRead(status);
    setAttempt(attempt + 1);
  }

  useEffect(() => {
    let active = true;
    const { started, running } = saves.current;
    // A list read around a choice can still have the old one selected.
    const isCurrent = () =>
      active && running === 0 && saves.current.started === started;
    api
      .list(provider)
      .then((listed) => {
        if (isCurrent()) {
          saved.current = listed.selected;
          setList(listed);
          setFailure(null);
        }
      })
      .catch((error: unknown) => {
        if (isCurrent()) {
          setFailure(errorMessage(error, "The models could not be read."));
          onFailure();
        }
      })
      .finally(() => {
        if (active) {
          setIsLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, [api, provider, attempt, onFailure]);

  const reload = useCallback(() => {
    setIsLoading(true);
    setAttempt((current) => current + 1);
  }, []);

  const select = (model: string) => {
    setList((current) => current && { ...current, selected: model });
  };

  const choose = async (model: string) => {
    if (list?.selected === model) {
      return;
    }
    const state = saves.current;
    state.started += 1;
    state.running += 1;
    const choice = state.started;
    select(model);
    setFailure(null);
    // One at a time, so the last choice is also the last one saved.
    const save = state.last.then(() => api.choose(provider, model));
    state.last = save.catch(() => undefined);
    try {
      await save;
      saved.current = model;
    } catch (error) {
      if (state.started === choice) {
        select(saved.current);
        setFailure(errorMessage(error, "The model could not be changed."));
      }
    } finally {
      state.running -= 1;
    }
  };

  return { list, isLoading, failure, reload, choose };
}
