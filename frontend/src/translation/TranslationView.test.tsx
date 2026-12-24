import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Translation, TranslationApi } from "./api";
import { TranslationView } from "./TranslationView";

const result: Translation = {
  text: "Hey there",
  provider: "ChatGPT",
  model: "Model A",
};

interface Call {
  text: string;
  signal: AbortSignal;
  emit: (text: string) => void;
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
    translate: (text, onDelta, signal) =>
      new Promise<Translation>((resolve, reject) => {
        calls.push({
          text,
          signal,
          emit: (piece) => {
            onDelta({ ...result, text: piece });
          },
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
      "The translation could not be completed. Try again.",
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

describe("TranslationView regenerate", () => {
  it("should send the text of the result again, not the edited one", async () => {
    const user = userEvent.setup();
    const { api, calls, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    await user.type(source(), " tudo bem");

    await press(user, "Regenerate");

    expect(calls.map((call) => call.text)).toEqual(["Oi", "Oi"]);
    expect(source()).toHaveValue("Oi tudo bem");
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
    await press(user, "Regenerate");
    act(() => {
      last().emit("Hi");
    });

    await user.keyboard("{Escape}");

    expect(output()).toHaveTextContent("Hey there");
    expect(output()).toHaveAttribute("aria-busy", "false");
    await press(user, "Regenerate");
    expect(calls.map((call) => call.text)).toEqual(["Oi", "Oi", "Oi"]);
  });

  it("should move the focus to Cancel when run from the keyboard", async () => {
    const user = userEvent.setup();
    const { api, last } = controlledApi();
    render(<TranslationView api={api} />);
    await user.type(source(), "Oi");
    await press(user, "Translate");
    await finish(last());
    await user.tab();
    expect(screen.getByRole("button", { name: "Copy" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Regenerate" })).toHaveFocus();

    await user.keyboard("{Enter}");

    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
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
    expect(screen.getByRole("status")).toHaveTextContent("Result copied");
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
    expect(
      screen.queryByRole("button", { name: "Regenerate" }),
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
    await press(user, "Regenerate");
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
