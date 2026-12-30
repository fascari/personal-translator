import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  fakeConnections,
  fakeFallbacks,
  fakeHistory,
  fakeModels,
  fakeProfiles,
  fakeSettings,
  savedSettings,
} from "../fakeApis";
import type { SettingsApi } from "../settings/api";
import { SettingsView } from "../settings/SettingsView";

function renderSettings(saveUpdateChecks: SettingsApi["saveUpdateChecks"]) {
  render(
    <SettingsView
      api={fakeSettings({ saveUpdateChecks })}
      connections={fakeConnections()}
      fallbacks={fakeFallbacks()}
      history={fakeHistory()}
      models={fakeModels()}
      profiles={fakeProfiles()}
    />,
  );
  return userEvent.setup();
}

function updatesSwitch() {
  return screen.findByRole("switch", {
    name: "Check for updates automatically",
  });
}

describe("UpdateSettings", () => {
  it("should turn off from the keyboard", async () => {
    const save = vi.fn((checksForUpdates: boolean) =>
      Promise.resolve({ ...savedSettings, checksForUpdates }),
    );
    const user = renderSettings(save);
    const toggle = await updatesSwitch();
    expect(toggle).toBeChecked();

    toggle.focus();
    await user.keyboard(" ");

    await waitFor(() => {
      expect(toggle).not.toBeChecked();
    });
    expect(save).toHaveBeenCalledExactlyOnceWith(false);
  });

  it("should stay on when the choice could not be saved", async () => {
    const user = renderSettings(() =>
      Promise.reject(new Error("Try that again.")),
    );
    const toggle = await updatesSwitch();

    await user.click(toggle);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try that again.",
    );
    expect(toggle).toBeChecked();
  });
});
