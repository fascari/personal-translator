import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { OpenAtLogin, SettingsApi } from "./api";

export function useOpenAtLogin(api: SettingsApi) {
  const [state, setState] = useState<OpenAtLogin | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const latest = useRef(0);
  const saving = useRef(0);

  const ask = useCallback(async (request: () => Promise<OpenAtLogin>) => {
    latest.current += 1;
    const asked = latest.current;
    try {
      const answer = await request();
      if (asked === latest.current) {
        setState(answer);
        setFailure(null);
      }
    } catch (error) {
      if (asked === latest.current) {
        setFailure(errorMessage(error, "macOS did not answer. Try again."));
      }
    }
  }, []);

  useEffect(() => {
    const read = () => {
      // The answer to a save is newer than anything read before it ends.
      if (saving.current === 0) {
        void ask(() => api.openAtLogin());
      }
    };
    read();
    // The user can change it in System Settings, and macOS does not tell the app.
    window.addEventListener("focus", read);
    return () => {
      window.removeEventListener("focus", read);
    };
  }, [api, ask]);

  const save = useCallback(
    async (isOn: boolean) => {
      saving.current += 1;
      await ask(() => api.saveOpenAtLogin(isOn));
      saving.current -= 1;
    },
    [api, ask],
  );

  return { state, failure, save };
}
