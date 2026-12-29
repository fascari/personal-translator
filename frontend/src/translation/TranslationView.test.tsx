import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  Delta,
  Translation,
  TranslationApi,
  TranslationRequest,
} from "./api";
import { neutral } from "../fakeApis";
import { TranslationError } from "./api";
import { OperationSelector } from "./OperationSelector";
import { TranslationView as View } from "./TranslationView";
import type { Operation } from "./options";
import { useComposer } from "./useComposer";

interface ViewProps {
  api: TranslationApi;
  operation?: Operation;
  session?: string | null;
}

function TranslationView({
  api,
  operation = "translate",
  session,
}: ViewProps) {
  const composer = useComposer({ ...neutral, defaultOperation: operation });
  return <View api={api} composer={composer} session={session} />;
}

const result: Translation = {
  text: "Hey there",
  provider: "ChatGPT",
  model: "Model A",
};

interface Call {
  request: TranslationRequest;
  text: string;
  signal: AbortSignal;
  emit: (text: string) => void;
  emitFrom: (delta: Delta) => void;
  resolve: (translation: Translation) => void;
  reject: (reason: unknown) => void;
}

function controlledApi() {
  const calls: Call[] = [];
  const copied = vi.fn<(text: string) => Promise<void>>(() =>
    Promise.resolve(),
  );
  const api: TranslationApi = {
    copy: copied,
    translate: (request, onDelta, signal) =>
      new Promise<Translation>((resolve, reject) => {
        calls.push({
          request,
          text: request.text,
          signal,
          emit: (piece) => {
            onDelta({ ...result, text: piece });
          },
          emitFrom: onDelta,
          resolve,
          reject,
        });
      }),
  };
  const last = () => {
    const call = calls.at(-1);
    if (!call) {
      throw new Error("nothing was requested");
    }
    return call;
  };
  return { api, calls, copied, last };
}

type User = ReturnType<typeof userEvent.setup>;

async function press(user: User, name: string) {
  await user.click(screen.getByRole("button", { name }));
}

async function finish(call: Call, text = result.text) {
  await act(async () => {
    call.resolve({ ...result, text });
    await Promise.resolve();
  });
}

function source() {
  return screen.getByRole("textbox", { name: "Source text" });
}

function output() {
  return screen.getByRole("region", { name: "Result" });
}

describe("TranslationView", () => {
  it("should run once with Cmd+Enter from anywhere but the refine box", async () => {
    const user = userEvent.setup();
    const { api, calls, copied, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    screen.getByRole("button", { name: "Clear" }).focus();

    await user.keyboard("{Meta>}{Enter}{/Meta}");
    expect(calls).toHaveLength(1);
    expect(source()).toHaveValue("Oi");
    await finish(last());
    screen.getByRole("button", { name: "Copy" }).focus();
    await user.keyboard("{Meta>}{Enter}{/Meta}");
    expect(calls).toHaveLength(2);
    expect(copied).not.toHaveBeenCalled();
    await finish(last());
    screen.getByRole("button", { name: "Shorter" }).focus();
    await user.keyboard("{Meta>}{Enter}{/Meta}");
    expect(calls).toHaveLength(3);
    expect(last().request).not.toHaveProperty("refinement");
    await finish(last());
    screen.getByRole("textbox", { name: "Refine the result" }).focus();
    await user.keyboard("{Meta>}{Enter}{/Meta}");

    expect(calls).toHaveLength(3);
  });

  it.each([
    { reason: "a held key", session: "ana", key: { repeat: true } },
    { reason: "text being composed", session: "ana", key: { isComposing: true } },
    { reason: "no provider", session: null, key: {} },
  ])("should not run with Cmd+Enter for $reason", async ({ session, key }) => {
    const user = userEvent.setup();
    const { api, calls } = controlledApi();
    render(<TranslationView api={api} session={session} />);
    await user.type(source(), "Oi");

    fireEvent.keyDown(source(), { key: "Enter", metaKey: true, ...key });

    expect(calls).toHaveLength(0);
  });

  it("should let the keyboard reach the result to scroll it", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    screen.getByRole("button", { name: "Copy" }).focus();

    await user.tab({ shift: true });

    expect(screen.getByText(result.text)).toHaveFocus();
  });

  it("should drop the partial text when another provider takes over", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    act(() => {
      last().emit("Partial");
    });
    expect(output()).toHaveTextContent("Partial");

    act(() => {
      last().emitFrom({ text: "", provider: "Ollama", model: "b", attempt: 1 });
    });
    expect(output()).not.toHaveTextContent("Partial");
    expect(output()).toHaveTextContent("Trying Ollama…");
    act(() => {
      last().emitFrom({
        text: "Hey",
        provider: "Ollama",
        model: "b",
        attempt: 1,
      });
    });
    expect(output()).toHaveTextContent("Hey");
    await act(async () => {
      last().resolve({
        text: "Hey",
        provider: "Ollama",
        model: "b",
        otherFailures: [
          { provider: "ChatGPT", model: "a", message: "The limit was reached." },
        ],
      });
      await Promise.resolve();
    });

    expect(output()).toHaveTextContent("Ollama, b");
    expect(
      screen.getByRole("list", { name: "Also tried" }),
    ).toHaveTextContent("ChatGPT, a did not answer. The limit was reached.");
  });

  it("should say what happened with each provider when all fail", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");

    await act(async () => {
      last().reject(
        new TranslationError({
          kind: "usage_limit",
          message: "The limit was reached.",
          otherFailures: [
            { provider: "Ollama", model: "b", message: "It is not running." },
          ],
        }),
      );
      await Promise.resolve();
    });

    expect(screen.getByRole("alert")).toHaveTextContent(
      "The limit was reached.",
    );
    expect(
      screen.getByRole("list", { name: "Also tried" }),
    ).toHaveTextContent("Ollama, b did not answer. It is not running.");
  });

  it("should stream the result and name who produced it", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);

    await user.type(source(), "Oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    expect(output()).toHaveAttribute("aria-busy", "true");
    act(() => {
      last().emit("Hey");
      last().emit(" th");
    });
    expect(output()).toHaveTextContent("Hey th");
    expect(output()).toHaveTextContent("ChatGPT, Model A");

    await act(async () => {
      last().resolve(result);
      await Promise.resolve();
    });

    expect(output()).toHaveTextContent("Hey there");
    expect(output()).toHaveTextContent("ChatGPT, Model A");
    expect(output()).toHaveAttribute("aria-busy", "false");
    expect(calls.map((call) => call.text)).toEqual(["Oi"]);
    expect(source()).toHaveValue("Oi");
  });

  it("should replace partial text with the reason of a failure", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    act(() => {
      last().emit("Hey");
    });

    await act(async () => {
      last().reject(new Error("The connection dropped."));
      await Promise.resolve();
    });

    expect(screen.getByRole("alert")).toHaveTextContent(
      "The connection dropped.",
    );
    expect(output()).toHaveAttribute("aria-live", "off");
    expect(output()).not.toHaveTextContent("Hey");
    expect(source()).toHaveValue("Oi");
    expect(screen.getByRole("button", { name: "Translate" })).toBeEnabled();
  });

  it("should give a general reason when a failure has none", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    await act(async () => {
      last().reject("boom");
      await Promise.resolve();
    });

    expect(screen.getByRole("alert")).toHaveTextContent(
      "The request could not be completed. Try again.",
    );
  });

  it("should translate from the keyboard, one request at a time", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);

    await user.tab();
    expect(source()).toHaveFocus();
    await user.keyboard("Oi{Meta>}{Enter}{/Meta}");
    expect(calls).toHaveLength(1);
    await user.keyboard("{Meta>}{Enter}{/Meta}");

    expect(calls).toHaveLength(1);
    expect(last().text).toBe("Oi");
    expect(source()).toHaveValue("Oi");
  });

  it("should run the button from the keyboard and keep the focus on it", async () => {
    const user = userEvent.setup();
    const { api, calls } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");

    await user.tab();
    await user.tab();
    await user.tab();
    await user.tab();
    expect(screen.getByRole("button", { name: "Clear" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Improve" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Translate" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(calls).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(calls).toHaveLength(1);
    expect(calls[0]?.signal.aborted).toBe(true);
    expect(screen.getByRole("button", { name: "Translate" })).toHaveFocus();
  });

  it("should request nothing for blank text", async () => {
    const user = userEvent.setup();
    const { api, calls } = controlledApi();
    render(<TranslationView api={api} />);

    expect(screen.getByRole("button", { name: "Translate" })).toBeDisabled();
    await user.type(source(), "  {Meta>}{Enter}{/Meta}");

    expect(calls).toHaveLength(0);
  });

  it("should clear the old result when a new request starts", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    await act(async () => {
      last().resolve(result);
      await Promise.resolve();
    });

    await user.click(screen.getByRole("button", { name: "Translate" }));

    expect(output()).not.toHaveTextContent("Hey there");
  });

  it("should add a line, not translate, on Enter alone", async () => {
    const user = userEvent.setup();
    const { api, calls } = controlledApi();
    render(<TranslationView api={api} />);

    await user.type(source(), "Oi{Enter}tudo bem");

    expect(source()).toHaveValue("Oi\ntudo bem");
    expect(calls).toHaveLength(0);
  });

  it("should ignore a piece that arrives after the result", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    await act(async () => {
      last().resolve(result);
      await Promise.resolve();
    });

    act(() => {
      last().emit("late");
    });

    expect(output()).toHaveTextContent("Hey there");
    expect(output()).not.toHaveTextContent("late");
  });
});

describe("TranslationView cancel", () => {
  it.each([
    {
      way: "the button",
      cancel: (user: User) => press(user, "Cancel"),
    },
    {
      way: "Esc in the source text",
      cancel: async (user: User) => {
        await user.click(source());
        await user.keyboard("{Escape}");
      },
    },
    {
      way: "Esc on the button",
      cancel: (user: User) => user.keyboard("{Escape}"),
    },
  ])("should discard the partial text with $way", async ({ cancel }) => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    act(() => {
      last().emit("Hey");
    });

    await cancel(user);
    await act(async () => {
      last().emit(" late");
      last().reject(new Error("Promise cancelled."));
      await Promise.resolve();
    });

    expect(last().signal.aborted).toBe(true);
    expect(calls).toHaveLength(1);
    expect(output()).toHaveTextContent(/^The result appears here$/);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(source()).toHaveValue("Oi");
    expect(screen.getByRole("button", { name: "Translate" })).toBeEnabled();
  });

  it("should keep a cancelled request out of the next one", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    const cancelled = last();
    await press(user, "Cancel");
    await press(user, "Translate");

    act(() => {
      cancelled.emit("old");
    });
    await finish(cancelled, "old result");

    expect(calls).toHaveLength(2);
    expect(output()).not.toHaveTextContent("old");
    await user.keyboard("{Escape}");
    expect(last().signal.aborted).toBe(true);
  });

  it.each([{ isComposing: true }, { keyCode: 229 }, { repeat: true }])(
    "should ignore Esc while an accent is typed or the key is held, %o",
    async (init) => {
      const user = userEvent.setup();
      const { api, last } = controlledApi();
      render(<TranslationView api={api} />);
      await user.type(source(), "Oi");
      await press(user, "Translate");

      fireEvent.keyDown(source(), { key: "Escape", ...init });

      expect(last().signal.aborted).toBe(false);
    },
  );
});

describe("TranslationView cancel and translate buttons", () => {
  it("should not translate again when the result lands while Cancel is pressed", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");

    await user.pointer({
      keys: "[MouseLeft>]",
      target: screen.getByRole("button", { name: "Cancel" }),
    });
    await finish(last());
    await user.pointer({
      keys: "[/MouseLeft]",
      target: screen.getByRole("button", { name: "Translate" }),
    });

    expect(calls).toHaveLength(1);
    expect(output()).toHaveTextContent("Hey there");
    expect(screen.getByRole("button", { name: "Translate" })).toHaveFocus();
  });

  it("should still cancel after the source is cleared", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await user.clear(source());

    await press(user, "Cancel");

    expect(last().signal.aborted).toBe(true);
  });

  it("should leave the focus in the source text when run from there", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);

    await user.type(source(), "Oi{Meta>}{Enter}{/Meta}");
    expect(source()).toHaveFocus();
    await finish(last());

    expect(source()).toHaveFocus();
  });
});

describe("TranslationView run again", () => {
  it("should send the text on the screen, not the one of the result", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    await user.type(source(), " tudo bem");

    await press(user, "Translate");

    expect(calls.map((call) => call.text)).toEqual(["Oi", "Oi tudo bem"]);
    expect(output()).not.toHaveTextContent("Hey there");
    await finish(last(), "Hi");
    expect(output()).toHaveTextContent("Hi");
  });

  it("should bring the previous result back when cancelled", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    await press(user, "Translate");
    act(() => {
      last().emit("Hi");
    });

    await user.keyboard("{Escape}");

    expect(output()).toHaveTextContent("Hey there");
    expect(output()).toHaveAttribute("aria-busy", "false");
    await press(user, "Translate");
    expect(calls.map((call) => call.text)).toEqual(["Oi", "Oi", "Oi"]);
  });
});

describe("TranslationView copy", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it.each([
    { way: "the button", copy: (user: User) => press(user, "Copy") },
    {
      way: "Cmd+Shift+C",
      copy: (user: User) => user.keyboard("{Meta>}{Shift>}C{/Shift}{/Meta}"),
    },
  ])("should copy the result with $way and say so", async ({ copy }) => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const { api, copied, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());

    await copy(user);
    await act(() => Promise.resolve());

    expect(copied).toHaveBeenCalledExactlyOnceWith("Hey there");
    expect(screen.getByRole("button", { name: "Copied" })).toBeInTheDocument();
    expect(screen.getByText("Result copied")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(1500);
    });
    expect(screen.getByRole("button", { name: "Copied" })).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(500);
    });
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });

  it("should copy nothing before the result is complete", async () => {
    const user = userEvent.setup();
    const { api, copied, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    act(() => {
      last().emit("Hey");
    });

    await user.keyboard("{Meta>}{Shift>}C{/Shift}{/Meta}");

    expect(copied).not.toHaveBeenCalled();
    expect(
      screen.queryByRole("button", { name: "Copy" }),
    ).not.toBeInTheDocument();
  });

  it.each(["{Meta>}c{/Meta}", "{Shift>}C{/Shift}"])(
    "should leave %s alone",
    async (keys) => {
      const user = userEvent.setup();
      const { api, copied, last } = controlledApi();
      render(<TranslationView api={api} />);
      await user.type(source(), "Oi");
      await press(user, "Translate");
      await finish(last());

      await user.keyboard(keys);

      expect(copied).not.toHaveBeenCalled();
    },
  );

  it("should not call the next result copied when an old copy ends late", async () => {
    const user = userEvent.setup();
    const { api, copied, last } = controlledApi();
    let endCopy: () => void = () => undefined;
    copied.mockImplementation(
      () =>
        new Promise((resolve) => {
          endCopy = resolve;
        }),
    );
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    await press(user, "Copy");
    await press(user, "Translate");
    await finish(last(), "Hi");

    await act(async () => {
      endCopy();
      await Promise.resolve();
    });

    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });

  it("should say when the result could not be copied", async () => {
    const user = userEvent.setup();
    const { api, copied, last } = controlledApi();
    copied.mockRejectedValue(new Error("no clipboard"));
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());

    await press(user, "Copy");

    expect(screen.getByRole("alert")).toHaveTextContent(
      "The result could not be copied. Try again.",
    );
    expect(output()).toHaveTextContent("Hey there");
  });
});

function control(name: RegExp) {
  return screen.getByRole("button", { name });
}

describe("TranslationView languages", () => {
  it("should say which language it detected", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    expect(control(/From/)).toHaveTextContent("Detect language");

    await user.type(source(), "você viu isso?");

    expect(control(/From/)).toHaveTextContent("Portuguese (detected)");
    await press(user, "Translate");
    expect(last().request).toMatchObject({
      sourceLanguage: "pt-BR",
      targetLanguage: "en-US",
    });
  });

  it("should ask for the language when it is not sure", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);

    await user.type(source(), "LGTM{Meta>}{Enter}{/Meta}");

    expect(calls).toHaveLength(0);
    expect(
      screen.getByText("Choose the language of your text to translate it."),
    ).toBeInTheDocument();
    await user.click(control(/From/));
    await user.click(screen.getByRole("option", { name: "Portuguese" }));
    await press(user, "Translate");
    expect(last().request.sourceLanguage).toBe("pt-BR");
  });

  it("should suggest Improve for text in the target language and not switch alone", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);

    await user.type(source(), "this is already done{Meta>}{Enter}{/Meta}");

    expect(calls).toHaveLength(0);
    expect(
      screen.getByText(/already looks like English \(US\)/),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Translate" })).toBeDisabled();
    screen.getByRole("button", { name: "Improve" }).focus();
    await user.keyboard("{Enter}");
    expect(last().request.operation).toBe("improve");
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
    await finish(last(), "this is done");
    expect(screen.getByRole("button", { name: "Improve" })).toHaveFocus();
    expect(screen.getByRole("deletion")).toHaveTextContent("already");
  });

  it("should improve from Translate and still translate next", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    expect(screen.getByRole("button", { name: "Improve" })).toBeDisabled();

    await user.type(source(), "você viu isso?");
    await press(user, "Improve");
    await finish(last(), "Você viu isso?");
    await press(user, "Translate");

    expect(calls.map(({ request }) => request.operation)).toEqual([
      "improve",
      "translate",
    ]);
  });

  it("should swap the languages and keep the text", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "this is already done");

    await press(user, "Swap languages");

    expect(control(/From/)).toHaveTextContent("English (US)");
    expect(control(/To$/)).toHaveTextContent("Portuguese");
    expect(source()).toHaveValue("this is already done");
    await press(user, "Translate");
    expect(last().request).toMatchObject({
      sourceLanguage: "en-US",
      targetLanguage: "pt-BR",
    });
    await press(user, "Swap languages");
    expect(control(/From/)).toHaveTextContent("Portuguese");
    expect(control(/To$/)).toHaveTextContent("English (US)");
  });

  it("should never keep the same language on both sides", async () => {
    const user = userEvent.setup();
    const { api } = controlledApi();
    render(<TranslationView api={api} />);

    await user.click(control(/From/));
    await user.click(screen.getByRole("option", { name: "English (US)" }));
    expect(control(/To$/)).toHaveTextContent("Portuguese");
    await user.click(control(/To$/));
    await user.click(screen.getByRole("option", { name: "English (US)" }));

    expect(control(/From/)).toHaveTextContent("Portuguese");
  });

  it("should run Improve without knowing the language", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} operation="improve" />);

    await user.type(source(), "LGTM");
    await press(user, "Improve");

    expect(last().request.sourceLanguage).toBeUndefined();
    expect(
      screen.queryByRole("button", { name: /From/ }),
    ).not.toBeInTheDocument();
  });
});

describe("TranslationView clear", () => {
  it("should clear the text and the result and return to the text box", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    expect(screen.getByRole("button", { name: "Clear" })).toBeDisabled();
    await user.type(source(), "Oi");
    await press(user, "Translate");
    expect(screen.getByRole("button", { name: "Clear" })).toBeDisabled();
    await finish(last());

    await press(user, "Clear");

    expect(source()).toHaveValue("");
    expect(source()).toHaveFocus();
    expect(output()).toHaveTextContent(/^The result appears here$/);
  });

  it("should detect the language of the next text again", async () => {
    const user = userEvent.setup();
    const { api } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "LGTM");
    await user.click(control(/From/));
    await user.click(screen.getByRole("option", { name: "Portuguese" }));

    await press(user, "Clear");
    await user.type(source(), "this is already done");

    expect(control(/From/)).toHaveTextContent("English (US) (detected)");
  });
});

describe("TranslationView tabs", () => {
  function Tabs({ api }: { api: TranslationApi }) {
    const composer = useComposer(neutral);
    return (
      <>
        <OperationSelector
          value={composer.operation}
          onChange={composer.chooseOperation}
        />
        <View api={api} composer={composer} />
      </>
    );
  }

  async function open(user: User, name: string) {
    await user.click(screen.getByRole("radio", { name }));
  }

  it("should bring back the result of each tab", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<Tabs api={api} />);
    await user.type(source(), "I has a question");
    await press(user, "Improve");
    await finish(last(), "I have a question");

    await open(user, "Explain");
    expect(output()).toHaveTextContent(/^The result appears here$/);
    await press(user, "Explain");
    await finish(last(), "Uma pergunta");
    await open(user, "Translate");

    expect(screen.getByRole("insertion")).toHaveTextContent("have");
    expect(
      screen.getByRole("button", { name: "Replace text" }),
    ).toBeInTheDocument();
    await open(user, "Explain");
    expect(output()).toHaveTextContent("Uma pergunta");
  });

  it("should finish in its own tab after the user leaves it", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<Tabs api={api} />);
    await open(user, "Explain");
    await user.type(source(), "LGTM");
    await press(user, "Explain");

    await open(user, "Translate");
    await finish(last(), "Parece bom");

    expect(output()).toHaveTextContent(/^The result appears here$/);
    await open(user, "Explain");
    expect(output()).toHaveTextContent("Parece bom");
  });

  it("should clear every tab", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<Tabs api={api} />);
    await open(user, "Explain");
    await user.type(source(), "LGTM");
    await press(user, "Explain");
    await finish(last(), "Parece bom");
    await open(user, "Translate");

    await press(user, "Clear");
    await open(user, "Explain");

    expect(output()).toHaveTextContent(/^The result appears here$/);
  });
});

describe("TranslationView changes", () => {
  async function improve(user: User, text: string, improved: string) {
    const controlled = controlledApi();
    render(<TranslationView api={controlled.api} operation="improve" />);
    await user.type(source(), text);
    await press(user, "Improve");
    await finish(controlled.last(), improved);
    return controlled;
  }

  it("should mark what Improve changed and copy only the result", async () => {
    const user = userEvent.setup();
    const { copied } = await improve(
      user,
      "I has a question",
      "I have a question",
    );

    expect(screen.getByRole("deletion")).toHaveTextContent("has");
    expect(screen.getByRole("insertion")).toHaveTextContent("have");
    await press(user, "Copy");
    expect(copied).toHaveBeenCalledExactlyOnceWith("I have a question");
  });

  it("should hide and show the marks from the keyboard", async () => {
    const user = userEvent.setup();
    await improve(user, "I has a question", "I have a question");

    screen.getByRole("button", { name: "Hide changes" }).focus();
    await user.keyboard("{Enter}");

    expect(screen.queryByRole("deletion")).not.toBeInTheDocument();
    expect(screen.queryByRole("insertion")).not.toBeInTheDocument();
    expect(output()).toHaveTextContent("I have a question");
    expect(screen.getByRole("button", { name: "Show changes" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("insertion")).toBeInTheDocument();
  });

  it("should compare with the text that was sent, not the edited one", async () => {
    const user = userEvent.setup();
    await improve(user, "I has it", "I have it");

    await user.clear(source());
    await user.type(source(), "another text");

    expect(screen.getByRole("deletion")).toHaveTextContent(/^has$/);
  });

  it("should replace the text and bring it back from the keyboard", async () => {
    const user = userEvent.setup();
    await improve(user, "I has a question", "I have a question");
    await user.type(source(), " now");

    screen.getByRole("button", { name: "Replace text" }).focus();
    await user.keyboard("{Enter}");
    expect(source()).toHaveValue("I have a question");
    expect(screen.getByRole("button", { name: "Undo replace" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(source()).toHaveValue("I has a question now");
    expect(
      screen.getByRole("button", { name: "Replace text" }),
    ).toBeInTheDocument();
  });

  it("should not undo over text edited after the replacement", async () => {
    const user = userEvent.setup();
    await improve(user, "I has a question", "I have a question");
    await press(user, "Replace text");

    await user.type(source(), " now");

    expect(
      screen.queryByRole("button", { name: "Undo replace" }),
    ).not.toBeInTheDocument();
    expect(source()).toHaveValue("I have a question now");
  });

  it("should say when there was nothing to change", async () => {
    const user = userEvent.setup();
    await improve(user, "I have it", "I have it");

    expect(screen.getByText("Nothing to change")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Hide changes" }),
    ).not.toBeInTheDocument();
  });

  it("should not mark a translation", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());

    expect(screen.queryByRole("insertion")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Replace text" }),
    ).not.toBeInTheDocument();
  });
});
