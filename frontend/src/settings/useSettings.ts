import { useCallback, useEffect, useState } from "react";
import type { Retention, Settings, SettingsApi } from "./api";

export type SettingsState = ReturnType<typeof useSettings>;

export function useSettings(api: SettingsApi) {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [hasFailed, setHasFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);

  const reload = useCallback(() => {
    setAttempt((current) => current + 1);
  }, []);

  useEffect(() => api.onChange(reload), [api, reload]);

  useEffect(() => {
    let active = true;
    api
      .load()
      .then((loaded) => {
        if (active) {
          setSettings(loaded);
          setHasFailed(false);
        }
      })
      .catch(() => {
        if (active) {
          setHasFailed(true);
        }
      });
    return () => {
      active = false;
    };
  }, [api, attempt]);

  const saveDisplayName = useCallback(
    async (name: string) => {
      setSettings(await api.saveDisplayName(name));
    },
    [api],
  );

  const saveOllamaAddress = useCallback(
    async (address: string) => {
      setSettings(await api.saveOllamaAddress(address));
    },
    [api],
  );

  const saveHistory = useCallback(
    async (isOn: boolean) => {
      setSettings(await api.saveHistory(isOn));
    },
    [api],
  );

  const saveHistoryRetention = useCallback(
    async (retention: Retention) => {
      setSettings(await api.saveHistoryRetention(retention));
    },
    [api],
  );

  const saveUpdateChecks = useCallback(
    async (isOn: boolean) => {
      setSettings(await api.saveUpdateChecks(isOn));
    },
    [api],
  );

  return {
    settings,
    hasFailed,
    reload,
    saveDisplayName,
    saveOllamaAddress,
    saveHistory,
    saveHistoryRetention,
    saveUpdateChecks,
  };
}
