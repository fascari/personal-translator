import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  ana,
  fakeConnections,
  fakeFallbacks,
  fakeHistory,
  fakeModels,
  fakeProfiles,
  fakeSettings,
  inactive,
  localOllama,
  savedSettings,
} from "../fakeApis";
import type { SettingsApi } from "./api";
import { SettingsView } from "./SettingsView";

async function openConnections(user: ReturnType<typeof userEvent.setup>) {
  (await screen.findByRole("tab", { name: "General" })).focus();
  await user.keyboard("{ArrowRight}");
}

describe("SettingsView", () => {
  it("should save the name from the keyboard", async () => {
    const user = userEvent.setup();
    const save = vi.fn((displayName: string) =>
      Promise.resolve({ ...savedSettings, displayName }),
    );
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({ saveDisplayName: save })}
        connections={fakeConnections()}
      />,
    );
    const name = await screen.findByRole("textbox", { name: "Your name" });
    expect(name).toHaveValue("Ana Souza");
    expect(screen.getByRole("button", { name: "Save Your name" })).toBeDisabled();

    await user.tab();
    await user.tab();
    expect(name).toHaveFocus();
    await user.clear(name);
    await user.keyboard("Bia{Enter}");

    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: "Save Your name" }),
      ).toBeDisabled();
    });
    expect(save).toHaveBeenCalledExactlyOnceWith("Bia");
    expect(name).toHaveValue("Bia");
  });

  it("should warn that text leaves this Mac for another address", async () => {
    const user = userEvent.setup();
    const save = vi.fn(() =>
      Promise.resolve({
        ...savedSettings,
        ollamaAddress: "http://192.168.1.5:11434",
        ollamaIsLocal: false,
      }),
    );
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({ saveOllamaAddress: save })}
        connections={fakeConnections()}
      />,
    );
    await openConnections(user);
    const address = screen.getByRole("textbox", { name: "Ollama address" });
    expect(address).not.toHaveAccessibleDescription();
    expect(
      screen.getByRole("region", { name: "If it can't answer, try" }),
    ).toBeVisible();

    await user.clear(address);
    await user.type(address, "192.168.1.5");
    await user.click(
      screen.getByRole("button", { name: "Save Ollama address" }),
    );

    await waitFor(() => {
      expect(address).toHaveValue("http://192.168.1.5:11434");
    });
    expect(address).toHaveAccessibleDescription(/your text leaves it/);
    expect(save).toHaveBeenCalledExactlyOnceWith("192.168.1.5");
  });

  it("should keep a refused address on screen with the reason", async () => {
    const user = userEvent.setup();
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({
          saveOllamaAddress: () =>
            Promise.reject(new Error("This address is not valid.")),
        })}
        connections={fakeConnections()}
      />,
    );
    await openConnections(user);
    const address = screen.getByRole("textbox", { name: "Ollama address" });

    await user.clear(address);
    await user.type(address, "nope{Enter}");

    await waitFor(() => {
      expect(address).toHaveAccessibleDescription(
        /This address is not valid\./,
      );
    });
    expect(address).toHaveValue("nope");
    expect(address).toBeInvalid();
  });

  it("should choose the active provider from the keyboard", async () => {
    const user = userEvent.setup();
    let listed = [ana, inactive(localOllama)];
    const activate = vi.fn(() => {
      listed = [inactive(ana), localOllama];
      return Promise.resolve();
    });
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings()}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          activate,
        })}
      />,
    );
    await openConnections(user);
    expect(await screen.findByRole("radio", { name: "ChatGPT" })).toBeChecked();

    await user.tab();
    await user.keyboard("{ArrowDown}");

    await waitFor(() => {
      expect(screen.getByRole("radio", { name: "Ollama" })).toBeChecked();
    });
    expect(activate).toHaveBeenCalledExactlyOnceWith("ollama");
  });

  it("should send the user to the main window when nothing is connected", async () => {
    const user = userEvent.setup();
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()} profiles={fakeProfiles()} api={fakeSettings()} connections={fakeConnections()} />,
    );
    await openConnections(user);

    expect(
      await screen.findByText(/Choose a provider in the main window/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
  });

  it("should offer to read the settings again", async () => {
    const user = userEvent.setup();
    const load = vi
      .fn<SettingsApi["load"]>()
      .mockRejectedValueOnce(new Error("locked"))
      .mockResolvedValue(savedSettings);
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({ load })}
        connections={fakeConnections()}
      />,
    );

    await user.click(await screen.findByRole("button", { name: "Try again" }));

    expect(
      await screen.findByRole("textbox", { name: "Your name" }),
    ).toHaveValue("Ana Souza");
  });

  it("should keep what is typed while the last value is saved", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => undefined;
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({
          saveDisplayName: (displayName) =>
            new Promise((resolve) => {
              finish = () => {
                resolve({ ...savedSettings, displayName });
              };
            }),
        })}
        connections={fakeConnections()}
      />,
    );
    const name = await screen.findByRole("textbox", { name: "Your name" });

    await user.type(name, " 1{Enter}23");
    await act(() => {
      finish();
      return Promise.resolve();
    });

    expect(name).toHaveValue("Ana Souza 123");
    expect(screen.getByRole("button", { name: "Save Your name" })).toBeEnabled();
  });

  it("should ask for an address when the current one is not valid", async () => {
    const user = userEvent.setup();
    const load = () =>
      Promise.resolve({
        ...savedSettings,
        ollamaAddress: "",
        ollamaIsLocal: false,
      });
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings({ load })}
        connections={fakeConnections()}
      />,
    );
    await openConnections(user);

    expect(
      screen.getByRole("textbox", { name: "Ollama address" }),
    ).toHaveAccessibleDescription(/The current address is not valid/);
  });

  it("should say why the provider could not be changed", async () => {
    const user = userEvent.setup();
    render(
      <SettingsView
        fallbacks={fakeFallbacks()}
        models={fakeModels()}
        history={fakeHistory()}
        profiles={fakeProfiles()}
        api={fakeSettings()}
        connections={fakeConnections({
          list: () => Promise.resolve([ana, inactive(localOllama)]),
          activate: () => Promise.reject(new Error("Try again later.")),
        })}
      />,
    );
    await openConnections(user);

    await user.click(await screen.findByRole("radio", { name: "Ollama" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try again later.",
    );
    expect(screen.getByRole("radio", { name: "ChatGPT" })).toBeChecked();
  });
});
