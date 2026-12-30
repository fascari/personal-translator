import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "../App";
import {
  ana,
  fakeConnections,
  fakeHistory,
  fakeModels,
  fakePanel,
  fakeProfiles,
  fakeSettings,
  fakeUpdates,
  savedEntry,
  savedSettings,
} from "../fakeApis";
import type { SettingsApi } from "../settings/api";
import type { TranslationApi } from "../translation/api";
import type { HistoryApi, HistoryQuery } from "./api";

const updates = fakeUpdates();

const newer = {
  ...savedEntry,
  id: 2,
  operation: "improve" as const,
  source: "She go home",
  result: "She goes home",
};

function fakeEntries() {
  let entries = [newer, savedEntry];
  const calls = {
    list: vi.fn(({ search }: HistoryQuery) =>
      Promise.resolve({
        entries: entries.filter(({ source }) => source.includes(search)),
        hasMore: false,
      }),
    ),
    remove: vi.fn((id: number) => {
      entries = entries.filter((entry) => entry.id !== id);
      return Promise.resolve();
    }),
    clear: vi.fn(() => {
      entries = [];
      return Promise.resolve();
    }),
    setSidebarWidth: vi.fn(() => Promise.resolve()),
  };
  const { list, remove, clear, setSidebarWidth } = calls;
  const api = fakeHistory({ list, delete: remove, clear, setSidebarWidth });
  return { api, ...calls };
}

interface Overrides {
  history?: HistoryApi;
  settings?: SettingsApi;
  translate?: TranslationApi["translate"];
}

function renderApp({
  history = fakeEntries().api,
  settings = fakeSettings({
    load: () => Promise.resolve({ ...savedSettings, history: "on" }),
  }),
  translate = () => Promise.reject(new Error("not used")),
}: Overrides = {}) {
  render(
    <App
      panel={fakePanel()}
      updates={updates}
      connections={fakeConnections({ list: () => Promise.resolve([ana]) })}
      history={history}
      models={fakeModels()}
      profiles={fakeProfiles()}
      settings={settings}
      translation={{ translate, copy: () => Promise.resolve() }}
    />,
  );
  return userEvent.setup();
}

type User = ReturnType<typeof userEvent.setup>;

async function openHistory(user: User) {
  await user.click(await screen.findByRole("button", { name: "History" }));
  return screen.findByRole("grid", { name: "Entries" });
}

function sourceBox() {
  return screen.getByRole("textbox", { name: "Source text" });
}

describe("HistorySidebar", () => {
  it("should widen the window only while it is open", async () => {
    const { api: history, ...calls } = fakeEntries();
    const user = renderApp({ history });
    await openHistory(user);
    expect(calls.setSidebarWidth).toHaveBeenLastCalledWith(280);

    await user.click(screen.getByRole("button", { name: "History" }));

    expect(calls.setSidebarWidth).toHaveBeenLastCalledWith(0);
    expect(
      screen.queryByRole("complementary", { name: "History" }),
    ).not.toBeInTheDocument();
  });

  it("should reopen an entry from the keyboard with its text, choices and result", async () => {
    const user = renderApp();
    const list = await openHistory(user);
    expect(list).toHaveTextContent("Improve, Ollama, Model B");

    expect(
      screen.getByRole("searchbox", { name: "Search history" }),
    ).toHaveFocus();
    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}");

    expect(sourceBox()).toHaveValue("The meeting is off");
    const output = screen.getByRole("region", { name: "Result" });
    expect(output).toHaveTextContent("A reunião caiu");
    expect(output).toHaveTextContent("Ollama, Model B");
    expect(screen.getByRole("radio", { name: "Translate" })).toBeChecked();
    expect(screen.getByRole("button", { name: /Tone/ })).toHaveTextContent(
      "Formal",
    );
    expect(
      screen.getByRole("button", { name: /English \(detected\)|English.*detected/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Portuguese/ }),
    ).toBeInTheDocument();
  });

  it("should keep the language the user had chosen for an unclear text", async () => {
    const entry = { ...savedEntry, source: "ok" };
    const user = renderApp({
      history: fakeHistory({
        list: () => Promise.resolve({ entries: [entry], hasMore: false }),
      }),
    });
    await openHistory(user);

    await user.click(screen.getByRole("row", { name: /ok/ }));

    expect(
      screen.getByRole("button", { name: /English \(US\)/ }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/detected/)).not.toBeInTheDocument();
  });

  it("should follow a change made in the Settings window", async () => {
    const listeners: (() => void)[] = [];
    let entries = [savedEntry];
    const user = renderApp({
      history: fakeHistory({
        list: () => Promise.resolve({ entries, hasMore: false }),
        onChange: (listener) => {
          listeners.push(listener);
          return () => undefined;
        },
      }),
    });
    await openHistory(user);

    entries = [];
    act(() => {
      listeners.forEach((listener) => {
        listener();
      });
    });

    expect(await screen.findByText("No entries yet")).toBeInTheDocument();
  });

  it("should not bring back a deleted entry when an older read ends late", async () => {
    let finish: () => void = () => undefined;
    const list = vi
      .fn<HistoryApi["list"]>()
      .mockResolvedValueOnce({ entries: [newer, savedEntry], hasMore: false })
      .mockImplementation(
        () =>
          new Promise((resolve) => {
            finish = () => {
              resolve({ entries: [newer, savedEntry], hasMore: false });
            };
          }),
      );
    const user = renderApp({
      history: fakeHistory({ list }),
      translate: () =>
        Promise.resolve({ text: "Hi", provider: "ChatGPT", model: "Model A" }),
    });
    await openHistory(user);
    await user.type(sourceBox(), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    await waitFor(() => {
      expect(list).toHaveBeenCalledTimes(2);
    });

    const row = screen.getByRole("row", { name: /She go home/ });
    await user.click(within(row).getByRole("button", { name: /Delete/ }));
    await act(() => {
      finish();
      return Promise.resolve();
    });

    expect(screen.queryByText("She go home")).not.toBeInTheDocument();
    expect(screen.getByText("The meeting is off")).toBeInTheDocument();
  });

  it("should bring older entries when the ones on screen are deleted", async () => {
    const list = vi
      .fn<HistoryApi["list"]>()
      .mockResolvedValueOnce({ entries: [newer], hasMore: true })
      .mockResolvedValue({ entries: [savedEntry], hasMore: false });
    const user = renderApp({ history: fakeHistory({ list }) });
    await openHistory(user);

    const row = screen.getByRole("row", { name: /She go home/ });
    await user.click(within(row).getByRole("button", { name: /Delete/ }));

    expect(await screen.findByText("The meeting is off")).toBeInTheDocument();
  });

  it("should not add older entries to another search", async () => {
    let finish: () => void = () => undefined;
    const user = renderApp({
      history: fakeHistory({
        list: ({ search, before }) =>
          before === undefined
            ? Promise.resolve({
                entries: [search === "" ? newer : savedEntry],
                hasMore: search === "",
              })
            : new Promise((resolve) => {
                finish = () => {
                  resolve({
                    entries: [{ ...newer, id: 0, source: "Too late" }],
                    hasMore: false,
                  });
                };
              }),
      }),
    });
    await openHistory(user);
    await user.click(screen.getByRole("button", { name: "Show more" }));
    await user.type(
      screen.getByRole("searchbox", { name: "Search history" }),
      "m",
    );
    await screen.findByText("The meeting is off");

    await act(() => {
      finish();
      return Promise.resolve();
    });

    expect(screen.queryByText("Too late")).not.toBeInTheDocument();
  });

  it("should show the reopened entry and not a request still running", async () => {
    let finish: () => void = () => undefined;
    const user = renderApp({
      translate: () =>
        new Promise((resolve) => {
          finish = () => {
            resolve({ text: "Late", provider: "ChatGPT", model: "Model A" });
          };
        }),
    });
    await openHistory(user);
    await user.type(sourceBox(), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    await user.click(screen.getByRole("row", { name: /The meeting is off/ }));
    await act(() => {
      finish();
      return Promise.resolve();
    });

    const output = screen.getByRole("region", { name: "Result" });
    expect(output).toHaveTextContent("A reunião caiu");
    expect(output).not.toHaveTextContent("Late");
  });

  it("should list a new result once it is done", async () => {
    const { api: history, ...calls } = fakeEntries();
    const user = renderApp({
      history,
      translate: () =>
        Promise.resolve({ text: "Hi", provider: "ChatGPT", model: "Model A" }),
    });
    await openHistory(user);
    expect(calls.list).toHaveBeenCalledOnce();

    await user.type(sourceBox(), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    await waitFor(() => {
      expect(calls.list).toHaveBeenCalledTimes(2);
    });
  });

  it("should search and say when nothing was found", async () => {
    const user = renderApp();
    await openHistory(user);
    const search = screen.getByRole("searchbox", { name: "Search history" });

    await user.type(search, "meeting");
    await waitFor(() => {
      expect(
        screen.queryByRole("row", { name: /She go home/ }),
      ).not.toBeInTheDocument();
    });
    expect(
      screen.getByRole("row", { name: /The meeting is off/ }),
    ).toBeInTheDocument();
    await user.type(search, "xyz");

    expect(await screen.findByText("Nothing found")).toBeInTheDocument();
  });

  it("should ignore an older search that answers late", async () => {
    const answers = new Map<string, () => void>();
    const history = fakeHistory({
      list: ({ search }) =>
        new Promise((resolve) => {
          answers.set(search, () => {
            resolve({
              entries: [{ ...savedEntry, source: `found ${search}` }],
              hasMore: false,
            });
          });
        }),
    });
    const user = renderApp({ history });
    await user.click(await screen.findByRole("button", { name: "History" }));
    await user.type(
      screen.getByRole("searchbox", { name: "Search history" }),
      "ab",
    );

    await act(() => {
      answers.get("ab")?.();
      answers.get("a")?.();
      return Promise.resolve();
    });

    expect(screen.getByText("found ab")).toBeInTheDocument();
    expect(screen.queryByText("found a")).not.toBeInTheDocument();
  });

  it("should show older entries after the ones already there", async () => {
    const list = vi.fn(({ before }: HistoryQuery) =>
      Promise.resolve(
        before === undefined
          ? { entries: [newer], hasMore: true }
          : { entries: [savedEntry], hasMore: false },
      ),
    );
    const user = renderApp({ history: fakeHistory({ list }) });
    await openHistory(user);

    await user.click(screen.getByRole("button", { name: "Show more" }));

    expect(await screen.findByText("The meeting is off")).toBeInTheDocument();
    expect(screen.getByText("She go home")).toBeInTheDocument();
    expect(list).toHaveBeenLastCalledWith({ search: "", before: 2 });
    expect(
      screen.queryByRole("button", { name: "Show more" }),
    ).not.toBeInTheDocument();
  });

  it("should delete one entry and keep the focus in the sidebar", async () => {
    const { api: history, ...calls } = fakeEntries();
    const user = renderApp({ history });
    await openHistory(user);
    const remove = async (name: RegExp) => {
      const row = screen.getByRole("row", { name });
      await user.click(within(row).getByRole("button", { name: /Delete/ }));
      await waitFor(() => {
        expect(screen.queryByRole("row", { name })).not.toBeInTheDocument();
      });
    };

    await remove(/She go home/);

    expect(calls.remove).toHaveBeenCalledExactlyOnceWith(2);
    expect(sourceBox()).toHaveValue("");
    expect(screen.getByRole("grid", { name: "Entries" })).toContainElement(
      document.activeElement as HTMLElement,
    );

    await remove(/The meeting is off/);

    expect(screen.getByText("No entries yet")).toBeInTheDocument();
    expect(
      screen.getByRole("searchbox", { name: "Search history" }),
    ).toHaveFocus();
  });

  it("should keep an entry that could not be deleted", async () => {
    const user = renderApp({
      history: fakeHistory({
        list: () => Promise.resolve({ entries: [newer], hasMore: false }),
        delete: () => Promise.reject(new Error("Try that again.")),
      }),
    });
    await openHistory(user);
    const row = screen.getByRole("row", { name: /She go home/ });

    await user.click(within(row).getByRole("button", { name: /Delete/ }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try that again.",
    );
    expect(row).toBeInTheDocument();
  });

  it("should ask before it clears everything", async () => {
    const { api: history, ...calls } = fakeEntries();
    const user = renderApp({ history });
    await openHistory(user);

    await user.click(screen.getByRole("button", { name: "Clear all…" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(calls.clear).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Clear all…" }));
    await user.click(screen.getByRole("button", { name: "Delete" }));

    expect(calls.clear).toHaveBeenCalledOnce();
    expect(await screen.findByText("No entries yet")).toBeInTheDocument();
  });

  it("should say that new results are not saved while it is off", async () => {
    const user = renderApp({ settings: fakeSettings() });
    await openHistory(user);

    expect(screen.getByText(/New results are not saved/)).toBeInTheDocument();
  });

  it("should offer to read the history again", async () => {
    const list = vi
      .fn<HistoryApi["list"]>()
      .mockRejectedValueOnce(new Error("The history could not be read."))
      .mockResolvedValue({ entries: [savedEntry], hasMore: false });
    const user = renderApp({ history: fakeHistory({ list }) });
    await user.click(await screen.findByRole("button", { name: "History" }));

    await user.click(await screen.findByRole("button", { name: "Try again" }));

    expect(await screen.findByText("The meeting is off")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});

describe("HistoryOffer", () => {
  it.each([
    { button: "Not now", tabs: 1, isOn: false, choice: "off" as const },
    { button: "Save history", tabs: 2, isOn: true, choice: "on" as const },
  ])(
    "should not ask again after $button from the keyboard",
    async ({ button, tabs, isOn, choice }) => {
      const saveHistory = vi.fn(() =>
        Promise.resolve({ ...savedSettings, history: choice }),
      );
      const user = renderApp({
        settings: fakeSettings({
          load: () =>
            Promise.resolve({ ...savedSettings, history: "not_asked" }),
          saveHistory,
        }),
      });

      const answer = await screen.findByRole("button", { name: button });
      screen.getByRole("button", { name: /Tone/ }).focus();
      for (let pressed = 0; pressed < tabs; pressed += 1) {
        await user.tab();
      }
      expect(answer).toHaveFocus();
      await user.keyboard("{Enter}");

      expect(saveHistory).toHaveBeenCalledExactlyOnceWith(isOn);
      await waitFor(() => {
        expect(
          screen.queryByRole("region", { name: "Save history" }),
        ).not.toBeInTheDocument();
      });
      expect(sourceBox()).toHaveFocus();
    },
  );

  it("should not ask someone who already chose", async () => {
    renderApp();

    await screen.findByRole("button", { name: /Voice/ });

    expect(
      screen.queryByRole("region", { name: "Save history" }),
    ).not.toBeInTheDocument();
  });

  it("should stay with the reason when the answer could not be saved", async () => {
    const user = renderApp({
      settings: fakeSettings({
        load: () => Promise.resolve({ ...savedSettings, history: "not_asked" }),
        saveHistory: () => Promise.reject(new Error("Try that again.")),
      }),
    });

    await user.click(await screen.findByRole("button", { name: "Not now" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try that again.",
    );
    expect(screen.getByRole("button", { name: "Not now" })).toBeEnabled();
  });
});

describe("Result", () => {
  it("should show a result that the history could not keep, and say so", async () => {
    const user = renderApp({
      translate: () =>
        Promise.resolve({
          text: "Hi",
          provider: "ChatGPT",
          model: "Model A",
          historyFailed: true,
        }),
    });

    await user.type(sourceBox(), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    expect(await screen.findByText("Hi")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This result could not be saved to the history.",
    );
  });
});
