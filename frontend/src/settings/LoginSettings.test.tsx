import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  fakeConnections,
  fakeFallbacks,
  fakeHistory,
  fakeModels,
  fakeProfiles,
  fakeSettings,
} from "../fakeApis";
import type { OpenAtLogin, SettingsApi } from "./api";
import { SettingsView } from "./SettingsView";

function renderSettings(overrides: Partial<SettingsApi>) {
  render(
    <SettingsView
      api={fakeSettings(overrides)}
      connections={fakeConnections()}
      fallbacks={fakeFallbacks()}
      history={fakeHistory()}
      models={fakeModels()}
      profiles={fakeProfiles()}
    />,
  );
  return userEvent.setup();
}

function loginSwitch() {
  return screen.findByRole("switch", { name: "Open at login" });
}

function answering(...states: OpenAtLogin[]) {
  const read = vi.fn<SettingsApi["openAtLogin"]>();
  for (const state of states) {
    read.mockResolvedValueOnce(state);
  }
  return read;
}

describe("LoginSettings", () => {
  it("should start off and turn on from the keyboard", async () => {
    const save = vi.fn(() => Promise.resolve("on" as const));
    const user = renderSettings({ saveOpenAtLogin: save });
    const toggle = await loginSwitch();
    expect(toggle).not.toBeChecked();
    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    toggle.focus();
    await user.keyboard(" ");

    await waitFor(() => {
      expect(toggle).toBeChecked();
    });
    expect(save).toHaveBeenCalledExactlyOnceWith(true);
  });

  it("should follow a change made in System Settings", async () => {
    renderSettings({ openAtLogin: answering("on", "blocked") });
    const toggle = await loginSwitch();
    await waitFor(() => {
      expect(toggle).toBeChecked();
    });

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });

    expect(await screen.findByRole("status")).toHaveTextContent(
      /macOS is blocking this/,
    );
    expect(toggle).not.toBeChecked();
  });

  it("should open System Settings from the keyboard when blocked", async () => {
    const show = vi.fn(() => Promise.resolve());
    const user = renderSettings({
      openAtLogin: answering("blocked"),
      showLoginItems: show,
    });

    (
      await screen.findByRole("button", { name: "Open System Settings" })
    ).focus();
    await user.keyboard("{Enter}");

    expect(show).toHaveBeenCalledOnce();
  });

  it("should stay off when macOS refuses the change", async () => {
    const user = renderSettings({
      saveOpenAtLogin: () =>
        Promise.reject(new Error("macOS did not accept this change.")),
    });
    const toggle = await loginSwitch();

    await user.click(toggle);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "macOS did not accept this change.",
    );
    expect(toggle).not.toBeChecked();
  });

  it("should keep the choice when the window gets the focus while saving", async () => {
    let finishSaving: (state: OpenAtLogin) => void = () => undefined;
    const user = renderSettings({
      openAtLogin: () => Promise.resolve("off"),
      saveOpenAtLogin: () =>
        new Promise((resolve) => {
          finishSaving = resolve;
        }),
    });
    const toggle = await loginSwitch();
    await user.click(toggle);

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });
    await act(() => {
      finishSaving("on");
      return Promise.resolve();
    });

    await waitFor(() => {
      expect(toggle).toBeChecked();
    });
  });

  it("should keep the choice when an older reading answers late", async () => {
    let answerLate: (state: OpenAtLogin) => void = () => undefined;
    const user = renderSettings({
      openAtLogin: () =>
        new Promise((resolve) => {
          answerLate = resolve;
        }),
      saveOpenAtLogin: () => Promise.resolve("on"),
    });
    const toggle = await loginSwitch();
    await user.click(toggle);
    await waitFor(() => {
      expect(toggle).toBeChecked();
    });

    await act(() => {
      answerLate("off");
      return Promise.resolve();
    });

    expect(toggle).toBeChecked();
  });
});
