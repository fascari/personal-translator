import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  fakeConnections,
  fakeFallbacks,
  fakeModels,
  fakeHistory,
  fakeProfiles,
  fakeSettings,
  savedSettings,
} from "../fakeApis";
import type { Retention, SettingsApi } from "../settings/api";
import { SettingsView } from "../settings/SettingsView";

function renderSettings(overrides: Partial<SettingsApi> = {}) {
  const calls: string[] = [];
  const history = fakeHistory({
    clear: vi.fn(() => {
      calls.push("clear");
      return Promise.resolve();
    }),
  });
  const settings = fakeSettings({
    load: () => Promise.resolve({ ...savedSettings, history: "on" }),
    saveHistory: vi.fn((isOn: boolean) => {
      calls.push(isOn ? "on" : "off");
      return Promise.resolve({
        ...savedSettings,
        history: isOn ? ("on" as const) : ("off" as const),
      });
    }),
    ...overrides,
  });
  render(
    <SettingsView
      fallbacks={fakeFallbacks()}
      models={fakeModels()}
      api={settings}
      connections={fakeConnections()}
      history={history}
      profiles={fakeProfiles()}
    />,
  );
  return { user: userEvent.setup(), calls };
}

function saveSwitch() {
  return screen.findByRole("switch", { name: "Save history" });
}

describe("HistorySettings", () => {
  it("should turn on from the keyboard without a question", async () => {
    const { user, calls } = renderSettings({
      load: () => Promise.resolve(savedSettings),
    });
    const toggle = await saveSwitch();
    expect(toggle).not.toBeChecked();

    toggle.focus();
    await user.keyboard(" ");

    await waitFor(() => {
      expect(toggle).toBeChecked();
    });
    expect(calls).toEqual(["on"]);
  });

  it.each([
    { button: "Keep entries", expected: ["off"] },
    { button: "Delete entries", expected: ["off", "clear"] },
  ])("should turn off with $button", async ({ button, expected }) => {
    const { user, calls } = renderSettings();
    const toggle = await saveSwitch();

    await user.click(toggle);
    await user.click(await screen.findByRole("button", { name: button }));

    await waitFor(() => {
      expect(toggle).not.toBeChecked();
    });
    expect(calls).toEqual(expected);
  });

  it("should stay on when the question is cancelled", async () => {
    const { user, calls } = renderSettings();
    const toggle = await saveSwitch();

    await user.click(toggle);
    await user.click(await screen.findByRole("button", { name: "Cancel" }));

    expect(toggle).toBeChecked();
    expect(calls).toEqual([]);
  });

  it("should delete nothing when it could not be turned off", async () => {
    const { user, calls } = renderSettings({
      saveHistory: () => Promise.reject(new Error("Try that again.")),
    });
    const toggle = await saveSwitch();

    await user.click(toggle);
    await user.click(
      await screen.findByRole("button", { name: "Delete entries" }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try that again.",
    );
    expect(toggle).toBeChecked();
    expect(calls).toEqual([]);
  });

  it("should choose how long entries are kept", async () => {
    const save = vi.fn((historyRetention: Retention) =>
      Promise.resolve({ ...savedSettings, historyRetention }),
    );
    const { user } = renderSettings({ saveHistoryRetention: save });
    await saveSwitch();
    const select = screen.getByRole("button", { name: /Keep entries for/ });
    expect(select).toHaveTextContent("Forever");

    select.focus();
    await user.keyboard("{Enter}{ArrowDown}{ArrowDown}{Enter}");

    await waitFor(() => {
      expect(select).toHaveTextContent("30 days");
    });
    expect(save).toHaveBeenCalledExactlyOnceWith("30_days");
  });
});
