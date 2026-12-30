import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Connection } from "../connections/api";
import {
  ana,
  anaVoice,
  fakeConnections,
  fakePanel,
  fakeProfiles,
  localOllama,
  neutral,
  twoProfiles,
} from "../fakeApis";
import type { ProfileList } from "../profiles/api";
import { TranslationError } from "../translation/api";
import type {
  Delta,
  FailureKind,
  Translation,
  TranslationApi,
  TranslationRequest,
} from "../translation/api";
import type { PanelApi } from "./api";
import { QuickPanel } from "./QuickPanel";

const result: Translation = {
  text: "Hey there",
  provider: "Ollama",
  model: "Model B",
};

interface Call {
  request: TranslationRequest;
  onDelta: (delta: Delta) => void;
  signal: AbortSignal;
  resolve: (translation: Translation) => void;
  reject: (reason: unknown) => void;
}

let measured: () => void;
let height: number;

beforeEach(() => {
  height = 0;
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: () => void) {
        measured = callback;
      }
      observe() {
        vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
          () => ({ height }) as DOMRect,
        );
      }
      disconnect() {
        vi.restoreAllMocks();
      }
      unobserve() {
        return undefined;
      }
    },
  );
  return () => {
    vi.unstubAllGlobals();
  };
});

interface Setup {
  listed?: Connection[];
  voices?: ProfileList;
  panel?: Partial<PanelApi>;
}

async function open({ listed = [ana], voices = twoProfiles, panel }: Setup = {}) {
  const calls: Call[] = [];
  const copy = vi.fn(() => Promise.resolve());
  const translation: TranslationApi = {
    copy,
    translate: (request, onDelta, signal) =>
      new Promise((resolve, reject) => {
        calls.push({ request, onDelta, signal, resolve, reject });
      }),
  };
  const hide = vi.fn(() => Promise.resolve());
  const openInMain = vi.fn<PanelApi["openInMain"]>(() => Promise.resolve());
  const api = fakePanel({ hide, openInMain, ...panel });
  render(
    <QuickPanel
      api={api}
      connections={fakeConnections({ list: () => Promise.resolve(listed) })}
      profiles={fakeProfiles({ list: () => Promise.resolve(voices) })}
      translation={translation}
    />,
  );
  await act(async () => {
    await Promise.resolve();
  });
  const last = () => {
    const call = calls.at(-1);
    if (!call) {
      throw new Error("nothing was requested");
    }
    return call;
  };
  return { hide, openInMain, calls, copy, last, user: userEvent.setup() };
}

async function settle(work: () => void) {
  await act(async () => {
    work();
    await Promise.resolve();
  });
}

const source = () => screen.getByRole("textbox", { name: "Source text" });
const button = (name: string) => screen.getByRole("button", { name });

describe("QuickPanel", () => {
  it("should be ready for typing when it opens and when it comes back", async () => {
    const { user } = await open();
    expect(source()).toHaveFocus();
    await user.keyboard("oi");
    button("Clear").focus();

    fireEvent.focus(window);

    expect(source()).toHaveFocus();
    expect(source()).toHaveValue("oi");
  });

  it.each([
    { text: "bom dia, você vem hoje?", from: "pt-BR", to: "en-US" },
    { text: "are you coming with us today?", from: "en-US", to: "pt-BR" },
  ])("should translate from $from to $to with Enter", async ({ text, from, to }) => {
    const { calls, user } = await open();

    await user.keyboard(`${text}{Enter}`);

    expect(calls.map(({ request }) => request)).toEqual([
      {
        operation: "translate",
        tone: "casual",
        sourceLanguage: from,
        targetLanguage: to,
        profileId: neutral.id,
        text,
      },
    ]);
  });

  it("should start with the operation and tone of the active profile", async () => {
    const { last, user } = await open({
      voices: { ...twoProfiles, selected: anaVoice.id },
    });

    await user.keyboard("bom dia, você vem hoje?{Enter}");

    expect(last().request).toEqual({
      operation: "improve",
      tone: "formal",
      sourceLanguage: "pt-BR",
      targetLanguage: "en-US",
      profileId: anaVoice.id,
      text: "bom dia, você vem hoje?",
    });
  });

  it("should break the line with Shift+Enter and leave a composition alone", async () => {
    const { calls, user } = await open();

    await user.keyboard("oi{Shift>}{Enter}{/Shift}gente");
    fireEvent.keyDown(source(), { key: "Enter", keyCode: 229 });

    expect(source()).toHaveValue("oi\ngente");
    expect(calls).toHaveLength(0);
  });

  it("should ask for a language it cannot detect, and run with the answer", async () => {
    const { calls, user } = await open();

    await user.keyboard("xyz{Enter}");
    expect(calls).toHaveLength(0);
    expect(
      screen.getByRole("group", { name: "Which language is your text in?" }),
    ).toBeVisible();
    expect(button("Portuguese")).toHaveFocus();
    await user.tab();
    await user.keyboard("{Enter}");

    expect(calls.map(({ request }) => request)).toEqual([
      {
        operation: "translate",
        tone: "casual",
        sourceLanguage: "en-US",
        targetLanguage: "pt-BR",
        profileId: neutral.id,
        text: "xyz",
      },
    ]);
    expect(screen.queryByRole("group", { name: /Which language/ })).toBeNull();
    expect(source()).toHaveFocus();
  });

  it("should run with Enter right after a choice, without asking the language to explain", async () => {
    const { last, user } = await open();
    await user.keyboard("xyz");
    await user.click(screen.getByRole("radio", { name: "Explain" }));

    await user.keyboard("{Enter}");

    expect(last().request.operation).toBe("explain");
    expect(last().request.sourceLanguage).toBeUndefined();
  });

  it("should cancel with the first Esc and hide with the next one", async () => {
    const { hide, last, user } = await open();
    await user.keyboard("oi gente{Enter}");

    await user.keyboard("{Escape}");
    expect(last().signal.aborted).toBe(true);
    expect(hide).not.toHaveBeenCalled();
    fireEvent.keyDown(source(), { key: "Escape", repeat: true });
    expect(hide).not.toHaveBeenCalled();
    await user.keyboard("{Escape}");

    expect(hide).toHaveBeenCalledOnce();
    expect(source()).toHaveValue("oi gente");
  });

  it("should hide with Cmd+W", async () => {
    const { hide, user } = await open();

    await user.keyboard("{Meta>}w{/Meta}");

    expect(hide).toHaveBeenCalledOnce();
  });

  it("should stream the result, copy it and clear everything", async () => {
    const { copy, last, user } = await open();
    await user.keyboard("oi gente{Enter}");

    act(() => {
      last().onDelta({ ...result, text: "Hey" });
    });
    expect(screen.getByRole("group", { name: "Result text" })).toHaveTextContent(
      "Hey",
    );
    await settle(() => {
      last().resolve(result);
    });
    await user.click(button("Copy"));
    expect(copy).toHaveBeenCalledExactlyOnceWith("Hey there");
    expect(button("Copied")).toBeVisible();
    await user.keyboard("{Meta>}{Shift>}c{/Shift}{/Meta}");
    expect(copy).toHaveBeenCalledTimes(2);

    await user.click(button("Clear"));

    expect(source()).toHaveValue("");
    expect(source()).toHaveFocus();
    expect(screen.queryByRole("region", { name: "Result" })).toBeNull();
  });

  it("should hand its text, choices and result to the main window", async () => {
    const { openInMain, last, user } = await open();
    await user.keyboard("oi gente{Enter}");
    expect(button("Open in main window")).toBeDisabled();
    await settle(() => {
      last().resolve({ ...result, historyId: 7 });
    });

    await user.click(button("Open in main window"));

    expect(openInMain).toHaveBeenCalledExactlyOnceWith({
      draft: {
        operation: "translate",
        tone: "casual",
        sourceLanguage: "pt-BR",
        targetLanguage: "en-US",
        source: "oi gente",
      },
      result: {
        request: {
          operation: "translate",
          text: "oi gente",
          sourceLanguage: "pt-BR",
          targetLanguage: "en-US",
        },
        translation: { ...result, historyId: 7 },
      },
    });
  });

  it("should send the current choices for a text edited after its result", async () => {
    const { openInMain, last, user } = await open();
    await user.keyboard("oi gente{Enter}");
    await settle(() => {
      last().resolve(result);
    });
    await user.click(screen.getByRole("radio", { name: "Improve" }));
    await user.clear(source());
    await user.keyboard("are you coming with us today?");

    await user.click(button("Open in main window"));

    expect(openInMain).toHaveBeenCalledExactlyOnceWith({
      draft: {
        operation: "improve",
        tone: "casual",
        sourceLanguage: "en-US",
        targetLanguage: "en-US",
        source: "are you coming with us today?",
      },
      result: {
        request: {
          operation: "translate",
          text: "oi gente",
          sourceLanguage: "pt-BR",
          targetLanguage: "en-US",
        },
        translation: result,
      },
    });
  });

  it("should detect the language again for an edited text to translate", async () => {
    const { openInMain, last, user } = await open();
    await user.keyboard("oi gente{Enter}");
    await settle(() => {
      last().resolve(result);
    });
    await user.clear(source());
    await user.keyboard("are you coming with us today?");

    await user.click(button("Open in main window"));

    expect(openInMain.mock.calls[0]?.[0]?.draft).toEqual({
      operation: "translate",
      tone: "casual",
      sourceLanguage: "en-US",
      targetLanguage: "pt-BR",
      source: "are you coming with us today?",
    });
  });

  it("should say that no provider is connected and take the text along", async () => {
    const { openInMain, calls, user } = await open({ listed: [] });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "No provider is connected",
    );
    await user.click(button("Open in main window"));
    expect(openInMain).toHaveBeenLastCalledWith(null);

    await user.click(source());
    await user.keyboard("oi gente{Enter}");
    await user.click(button("Open in main window"));

    expect(calls).toHaveLength(0);
    expect(openInMain).toHaveBeenLastCalledWith({
      draft: {
        operation: "translate",
        tone: "casual",
        sourceLanguage: "pt-BR",
        targetLanguage: "en-US",
        source: "oi gente",
      },
    });
  });

  it.each<{ kind: FailureKind; shown: string }>([
    { kind: "not_running", shown: "Ollama isn't running" },
    { kind: "usage_limit", shown: "Usage limit reached" },
    { kind: "other", shown: "Try again later." },
  ])("should explain a $kind failure and keep the text", async ({ kind, shown }) => {
    const { last, user } = await open({ listed: [localOllama] });
    await user.keyboard("oi gente{Enter}");

    await settle(() => {
      last().reject(new TranslationError({ kind, message: "Try again later." }));
    });

    expect(screen.getByRole("alert")).toHaveTextContent(shown);
    expect(source()).toHaveValue("oi gente");
  });

  it("should ask for the latest height once the last request is done", async () => {
    let finish: () => void = () => undefined;
    const resize = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    await open({ panel: { resize } });

    for (height of [200, 300, 420]) {
      measured();
    }
    expect(resize.mock.calls).toEqual([[200]]);
    await settle(() => {
      finish();
    });

    expect(resize.mock.calls).toEqual([[200], [420]]);
  });
});
