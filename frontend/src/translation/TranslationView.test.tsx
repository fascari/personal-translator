import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import type { Translation, TranslationApi } from "./api";
import { TranslationView } from "./TranslationView";

const result: Translation = {
  text: "Hey there",
  provider: "ChatGPT",
  model: "Model A",
};

interface Call {
  text: string;
  emit: (text: string) => void;
  resolve: (translation: Translation) => void;
  reject: (reason: unknown) => void;
}

function controlledApi() {
  const calls: Call[] = [];
  const api: TranslationApi = {
    translate: (text, onDelta) =>
      new Promise<Translation>((resolve, reject) => {
        calls.push({
          text,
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
  return { api, calls, last };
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
    await user.tab();
    await user.keyboard("{Enter}");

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
    expect(screen.getByRole("button")).toHaveFocus();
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
