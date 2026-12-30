import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "../App";
import {
  ana,
  anaVoice,
  fakeConnections,
  fakeHistory,
  fakeModels,
  fakePanel,
  fakeProfiles,
  fakeSettings,
  fakeUpdates,
  neutral,
  savedEntry,
  savedSettings,
} from "../fakeApis";
import type { Profile, ProfilesApi } from "../profiles/api";
import type { TranslationApi } from "../translation/api";
import type { HistoryApi } from "./api";

const updates = fakeUpdates();

const portuguese = {
  ...savedEntry,
  sourceLanguage: "pt-BR" as const,
  targetLanguage: "en-US" as const,
  source: "Vou revisar isso amanhã",
  result: "I will review it tomorrow",
};
const example = { source: portuguese.source, result: portuguese.result };
const translator: Profile = { ...anaVoice, defaultOperation: "translate" };
const fullVoice: Profile = {
  ...translator,
  examples: [1, 2, 3, 4, 5].map((position) => ({
    source: `Exemplo ${String(position)}`,
    result: `Example ${String(position)}`,
  })),
};

interface Overrides {
  entry?: typeof savedEntry;
  voice?: Profile;
  history?: Partial<HistoryApi>;
  profiles?: Partial<ProfilesApi>;
  translate?: TranslationApi["translate"];
}

function renderApp({
  entry = portuguese,
  voice = translator,
  history = {},
  profiles = {},
  translate = () => Promise.reject(new Error("not used")),
}: Overrides = {}) {
  render(
    <App
      panel={fakePanel()}
      updates={updates}
      connections={fakeConnections({ list: () => Promise.resolve([ana]) })}
      history={fakeHistory({
        list: () => Promise.resolve({ entries: [entry], hasMore: false }),
        ...history,
      })}
      models={fakeModels()}
      profiles={fakeProfiles({
        list: () =>
          Promise.resolve({
            profiles: [neutral, translator].map((profile) =>
              profile.id === voice.id ? voice : profile,
            ),
            selected: voice.id,
          }),
        ...profiles,
      })}
      settings={fakeSettings({
        load: () => Promise.resolve({ ...savedSettings, history: "on" }),
      })}
      translation={{ translate, copy: () => Promise.resolve() }}
    />,
  );
  return userEvent.setup();
}

type User = ReturnType<typeof userEvent.setup>;

async function reopen(user: User) {
  if (!screen.queryByRole("grid", { name: "Entries" })) {
    await user.click(await screen.findByRole("button", { name: "History" }));
  }
  const list = await screen.findByRole("grid", { name: "Entries" });
  await user.click(
    within(list).getByRole("row", { name: new RegExp(portuguese.source) }),
  );
}

async function translateText(user: User) {
  await user.type(
    await screen.findByRole("textbox", { name: "Source text" }),
    portuguese.source,
  );
  await user.click(screen.getByRole("button", { name: "Translate" }));
}

function good() {
  return screen.getByRole("button", { name: "Good result" });
}

function bad() {
  return screen.getByRole("button", { name: "Bad result" });
}

function addButton() {
  return screen.queryByRole("button", { name: /Add to examples/ });
}

describe("ResultRating", () => {
  it("should rate a new result from the keyboard and take it back", async () => {
    const rate = vi.fn(() => Promise.resolve());
    const user = renderApp({
      history: { rate },
      translate: () =>
        Promise.resolve({
          text: "Hi",
          provider: "ChatGPT",
          model: "Model A",
          historyId: 7,
        }),
    });
    await translateText(user);

    screen.getByRole("button", { name: "Copy" }).focus();
    await user.tab();
    expect(good()).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(good()).toHaveAttribute("aria-pressed", "true");
    await user.click(bad());
    expect(good()).toHaveAttribute("aria-pressed", "false");
    expect(bad()).toHaveAttribute("aria-pressed", "true");
    await user.click(bad());

    expect(bad()).toHaveAttribute("aria-pressed", "false");
    expect(rate.mock.calls).toEqual([
      [7, "liked"],
      [7, "disliked"],
      [7, ""],
    ]);
  });

  it("should not offer to rate a result that was not saved", async () => {
    const user = renderApp({
      translate: () =>
        Promise.resolve({ text: "Hi", provider: "ChatGPT", model: "Model A" }),
    });

    await translateText(user);

    expect(await screen.findByText("Hi")).toBeInTheDocument();
    expect(
      screen.queryByRole("group", { name: "Rating" }),
    ).not.toBeInTheDocument();
  });

  it("should reopen an entry with its last rating, even from an older list", async () => {
    const user = renderApp({ entry: { ...portuguese, rating: "liked" } });
    await reopen(user);
    expect(good()).toHaveAttribute("aria-pressed", "true");

    await user.click(bad());
    await reopen(user);

    expect(bad()).toHaveAttribute("aria-pressed", "true");
  });

  it("should keep the old rating and say why the new one was not saved", async () => {
    const user = renderApp({
      history: { rate: () => Promise.reject(new Error("It is gone.")) },
    });
    await reopen(user);

    await user.click(good());

    expect(await screen.findByRole("alert")).toHaveTextContent("It is gone.");
    expect(good()).toHaveAttribute("aria-pressed", "false");
    expect(addButton()).not.toBeInTheDocument();
  });

  it("should save one rating at a time", async () => {
    let finish: () => void = () => undefined;
    const rate = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const user = renderApp({ history: { rate } });
    await reopen(user);

    await user.click(good());
    await user.click(bad());
    finish();

    await waitFor(() => {
      expect(good()).toHaveAttribute("aria-pressed", "true");
    });
    expect(rate).toHaveBeenCalledExactlyOnceWith(portuguese.id, "liked");
  });

  it("should reopen an entry without the failure of another refine", async () => {
    const user = renderApp({
      translate: () => Promise.reject(new Error("It dropped.")),
    });
    await reopen(user);
    await user.click(screen.getByRole("button", { name: "Shorter" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("It dropped.");

    await reopen(user);

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should forget the rating of a result that was refined", async () => {
    const user = renderApp({
      entry: { ...portuguese, rating: "liked" },
      translate: () =>
        Promise.resolve({
          text: "Shorter now",
          provider: "ChatGPT",
          model: "Model A",
          historyId: portuguese.id,
        }),
    });
    await reopen(user);

    await user.click(screen.getByRole("button", { name: "Shorter" }));

    expect(await screen.findByText("Shorter now")).toBeInTheDocument();
    expect(good()).toHaveAttribute("aria-pressed", "false");
  });
});

describe("AddExample", () => {
  const liked = { ...portuguese, rating: "liked" as const };

  it("should add a liked result in one step and keep the focus", async () => {
    const addExample = vi.fn(() =>
      Promise.resolve({
        ...translator,
        examples: [...translator.examples, example],
      }),
    );
    const user = renderApp({ profiles: { addExample } });
    await reopen(user);
    expect(addButton()).not.toBeInTheDocument();
    await user.click(good());

    await user.tab();
    await user.tab();
    expect(addButton()).toHaveFocus();
    await user.keyboard("{Enter}");

    const added = await screen.findByText("In the examples of Ana's voice");
    expect(added).toHaveFocus();
    expect(addButton()).not.toBeInTheDocument();
    expect(addExample).toHaveBeenCalledExactlyOnceWith(
      translator.id,
      example,
      null,
    );
  });

  it("should ask which example to replace when the voice is full", async () => {
    const addExample = vi.fn(() =>
      Promise.resolve({
        ...fullVoice,
        examples: fullVoice.examples.with(1, example),
      }),
    );
    const user = renderApp({
      entry: liked,
      voice: fullVoice,
      profiles: { addExample },
    });
    await reopen(user);

    screen.getByRole("button", { name: "Add to examples…" }).focus();
    await user.keyboard("{Enter}");
    const menu = await screen.findByRole("menu", {
      name: "Add to examples…",
    });
    expect(menu).toHaveTextContent(
      "Ana's voice already has 5 examples. Choose the one to replace.",
    );
    expect(within(menu).getAllByRole("menuitem")).toHaveLength(5);
    expect(addExample).not.toHaveBeenCalled();
    await user.keyboard("{ArrowDown}{Enter}");

    expect(
      await screen.findByText("In the examples of Ana's voice"),
    ).toBeInTheDocument();
    expect(addExample).toHaveBeenCalledExactlyOnceWith(
      fullVoice.id,
      example,
      1,
    );
  });

  it("should replace nothing when the choice is closed", async () => {
    const addExample = vi.fn(() => Promise.resolve(fullVoice));
    const user = renderApp({
      entry: liked,
      voice: fullVoice,
      profiles: { addExample },
    });
    await reopen(user);
    await user.click(screen.getByRole("button", { name: "Add to examples…" }));
    await screen.findByRole("menu");

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    });
    expect(addExample).not.toHaveBeenCalled();
  });

  it.each([
    { name: "a built-in voice", entry: liked, voice: neutral },
    {
      name: "an improved text",
      entry: { ...liked, operation: "improve" as const },
      voice: translator,
    },
    {
      name: "a translation in the other direction",
      entry: {
        ...liked,
        sourceLanguage: "en-US" as const,
        targetLanguage: "pt-BR" as const,
      },
      voice: translator,
    },
  ])("should not be offered for $name", async ({ entry, voice }) => {
    const user = renderApp({ entry, voice });

    await reopen(user);

    expect(good()).toHaveAttribute("aria-pressed", "true");
    expect(addButton()).not.toBeInTheDocument();
  });

  it("should not offer the same example twice", async () => {
    const user = renderApp({
      entry: liked,
      voice: { ...translator, examples: [example] },
    });

    await reopen(user);

    expect(
      screen.getByText("In the examples of Ana's voice"),
    ).toBeInTheDocument();
    expect(addButton()).not.toBeInTheDocument();
  });

  it("should stay with the reason when it could not be added", async () => {
    const user = renderApp({
      entry: liked,
      profiles: {
        addExample: () => Promise.reject(new Error("Try that again.")),
      },
    });
    await reopen(user);

    await user.click(screen.getByRole("button", { name: "Add to examples" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Try that again.",
    );
    expect(addButton()).toBeInTheDocument();
  });
});
