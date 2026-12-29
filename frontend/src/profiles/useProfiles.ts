import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Example, Profile, ProfileList, ProfilesApi } from "./api";

export type ProfilesState = ReturnType<typeof useProfiles>;

export function useProfiles(api: ProfilesApi) {
  const [list, setList] = useState<ProfileList | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const lastRead = useRef(0);
  const choices = useRef({ running: 0, last: Promise.resolve() });

  const reload = useCallback(async () => {
    lastRead.current += 1;
    const read = lastRead.current;
    // A list read around a choice can still have the old one selected.
    const isCurrent = () =>
      lastRead.current === read && choices.current.running === 0;
    try {
      const listed = await api.list();
      if (isCurrent()) {
        setList(listed);
        setFailure(null);
      }
    } catch (error) {
      if (isCurrent()) {
        setFailure(errorMessage(error, "The profiles could not be read."));
      }
    }
  }, [api]);

  useEffect(() => {
    void Promise.resolve().then(reload);
    return api.onChange(() => void reload());
  }, [api, reload]);

  /** Shows a saved profile at once, because another change can supersede the next read. */
  const show = (saved: Profile) => {
    setList(
      (current) =>
        current && {
          ...current,
          profiles: current.profiles.map((profile) =>
            profile.id === saved.id ? saved : profile,
          ),
        },
    );
  };

  const choose = async (id: string) => {
    const state = choices.current;
    state.running += 1;
    setList((current) => current && { ...current, selected: id });
    // One at a time, so the last choice is also the last one saved.
    const saved = state.last.then(() => api.choose(id));
    state.last = saved.catch(() => undefined);
    let refusal: string | null = null;
    try {
      await saved;
    } catch (error) {
      refusal = errorMessage(error, "The profile could not be changed.");
    }
    state.running -= 1;
    await reload();
    if (refusal !== null) {
      setFailure(refusal);
    }
  };

  const addExample = async (
    id: string,
    example: Example,
    replace: number | null,
  ) => {
    show(await api.addExample(id, example, replace));
  };

  return { list, failure, reload, show, choose, addExample };
}
