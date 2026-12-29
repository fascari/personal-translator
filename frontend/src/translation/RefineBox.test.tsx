import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { neutral } from "../fakeApis";
import { TranslationError } from "./api";
import type { Translation, TranslationApi, TranslationRequest } from "./api";
import { OperationSelector } from "./OperationSelector";
import { TranslationView } from "./TranslationView";
import type { Operation, Tone } from "./options";
import { useComposer } from "./useComposer";

interface Call {
  request: TranslationRequest;
  signal: AbortSignal;
  emit: (text: string) => void;
  finish: (text: string) => Promise<void>;
  fail: (error: Error) => Promise<void>;
}

const producer = { provider: "ChatGPT", model: "Model A" };

function controlledApi() {
  const calls: Call[] = [];
  const api: TranslationApi = {
    copy: () => Promise.resolve(),
    translate: (request, onDelta, signal) =>
      new Promise<Translation>((resolve, reject) => {
        calls.push({
          request,
          signal,
          emit: (text) => {
            act(() => {
              onDelta({ ...producer, text });
            });
          },
          finish: (text) =>
            act(() => {
              resolve({ ...producer, text, historyId: 7 });
              return Promise.resolve();
            }),
          fail: (error) =>
            act(() => {
              reject(error);
              return Promise.resolve();
            }),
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

interface ViewProps {
  api: TranslationApi;
  operation: Operation;
  voice: string;
  tone: Tone;
  session: string;
  onFailure: () => void;
}

function View({
  api,
  operation,
  voice,
  tone,
  session,
  onFailure,
}: ViewProps) {
  const composer = useComposer({
    ...neutral,
    id: voice,
    defaultOperation: operation,
    defaultTone: tone,
  });
  return (
    <>
      <OperationSelector
        value={composer.operation}
        onChange={composer.chooseOperation}
      />
      <TranslationView
        api={api}
        composer={composer}
        session={session}
        onFailure={onFailure}
        renderFailure={({ kind }) =>
          kind === "usage_limit" ? <p role="alert">Limit card</p> : null
        }
      />
    </>
  );
}

const source = "Oi Caio, vou revisar isso amanhã";

async function renderResult(operation: Operation = "translate") {
  const user = userEvent.setup();
  const controlled = controlledApi();
  const onFailure = vi.fn();
  const props: ViewProps = {
    onFailure,
    api: controlled.api,
    operation,
    voice: "PROFILE001",
    tone: "casual",
    session: "a",
  };
  const { rerender } = render(<View {...props} />);
  await user.type(
    screen.getByRole("textbox", { name: "Source text" }),
    `${source}{Meta>}{Enter}{/Meta}`,
  );
  await controlled.last().finish("Hey Caio, first");
  return {
    user,
    onFailure,
    ...controlled,
    change: (next: Partial<ViewProps>) => {
      rerender(<View {...props} {...next} />);
    },
  };
}

function box() {
  return screen.getByRole("textbox", { name: "Refine the result" });
}

function output() {
  return screen.getByRole("region", { name: "Result" });
}

describe("RefineBox", () => {
  it("should send the source, the result on screen and one change", async () => {
    const { user, calls, last } = await renderResult();
    await user.type(
      screen.getByRole("textbox", { name: "Source text" }),
      " (edited)",
    );

    await user.type(box(), "drop the hey{Enter}");
    last().emit("Caio, sec");
    expect(output()).toHaveTextContent("Caio, sec");
    expect(output()).not.toHaveTextContent("Hey Caio, first");
    await last().finish("Caio, second");
    expect(output()).toHaveTextContent("Caio, second");
    expect(box()).toHaveValue("");
    expect(box()).toHaveFocus();
    await user.type(box(), "drier{Enter}");

    const request = {
      operation: "translate",
      tone: "casual",
      sourceLanguage: "pt-BR",
      targetLanguage: "en-US",
      profileId: "PROFILE001",
      text: source,
    };
    expect(calls.slice(1).map((call) => call.request)).toEqual([
      {
        ...request,
        refinement: {
          previous: "Hey Caio, first",
          instruction: "drop the hey",
          historyId: 7,
        },
      },
      {
        ...request,
        refinement: {
          previous: "Caio, second",
          instruction: "drier",
          historyId: 7,
        },
      },
    ]);
  });

  it.each([
    {
      name: "Shorter",
      instruction: "Make it shorter. Keep the meaning and every fact.",
    },
    {
      name: "More casual",
      instruction: "Make it more casual, as in a chat with a friend.",
    },
    {
      name: "No greeting",
      instruction: "Remove the greeting at the start. Change nothing else.",
    },
  ])(
    "should send one ready change for $name",
    async ({ name, instruction }) => {
      const { user, calls, last } = await renderResult();
      await user.type(box(), "not sent");
      const suggestion = screen.getByRole("button", { name });
      suggestion.focus();

      await user.keyboard("{Enter}");
      await user.keyboard("{Enter}");
      await user.type(box(), "{Enter}");

      expect(calls).toHaveLength(2);
      expect(last().request.refinement?.instruction).toBe(instruction);
      await last().finish("done");
      expect(box()).toHaveValue("not sent");
    },
  );

  it("should use the voice and the tone on the screen", async () => {
    const { user, last, change } = await renderResult();

    change({ voice: "PROFILE002", tone: "formal" });
    await user.click(screen.getByRole("button", { name: "Shorter" }));

    expect(last().request).toMatchObject({
      profileId: "PROFILE002",
      tone: "formal",
    });
  });

  it("should keep the direction of the result after a swap", async () => {
    const { user, last } = await renderResult();

    await user.click(screen.getByRole("button", { name: "Swap languages" }));
    await user.click(screen.getByRole("button", { name: "Shorter" }));

    expect(last().request).toMatchObject({
      sourceLanguage: "pt-BR",
      targetLanguage: "en-US",
    });
  });

  it("should keep what is typed while a change is running", async () => {
    const { user, last } = await renderResult();
    await user.type(box(), "drier{Enter}");

    await user.type(box(), " please");
    await last().finish("Drier");

    expect(box()).toHaveValue("drier please");
  });

  it("should keep the result and the typed change when cancelled", async () => {
    const { user, last } = await renderResult();
    await user.type(box(), "drier{Enter}");
    last().emit("partial");

    await user.keyboard("{Escape}");

    expect(last().signal.aborted).toBe(true);
    expect(output()).toHaveTextContent("Hey Caio, first");
    expect(output()).not.toHaveTextContent("partial");
    expect(box()).toHaveValue("drier");
    expect(box()).toHaveFocus();
  });

  it("should keep the result and say below it why it could not be refined", async () => {
    const { user, last, onFailure } = await renderResult();
    await user.type(box(), "drier{Enter}");
    last().emit("partial");

    await last().fail(new Error("The connection dropped."));

    expect(output()).toHaveTextContent("Hey Caio, first");
    expect(output()).not.toHaveTextContent("partial");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "The connection dropped.",
    );
    expect(box()).toHaveValue("drier");
    expect(onFailure).toHaveBeenCalledOnce();

    await user.click(screen.getByRole("button", { name: "Refine" }));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await last().finish("Drier");
    expect(output()).toHaveTextContent("Drier");
    expect(box()).toHaveFocus();
  });

  it("should drop a provider failure once the session changes", async () => {
    const { user, last, change } = await renderResult();
    await user.type(box(), "drier{Enter}");
    await last().fail(
      new TranslationError({ kind: "usage_limit", message: "Limit" }),
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Limit card");

    change({ session: "b" });

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(output()).toHaveTextContent("Hey Caio, first");
  });

  it("should send nothing blank and take at most 300 characters", async () => {
    const { user, calls } = await renderResult();

    await user.type(box(), "  {Enter}");

    expect(calls).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Refine" })).toBeDisabled();
    expect(box()).toHaveAttribute("maxlength", "300");
  });

  it("should be there for Improve and not for Explain", async () => {
    const { user, last } = await renderResult("improve");
    expect(box()).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Explain" }));
    await user.click(screen.getByRole("button", { name: "Explain" }));
    await last().finish("It means hi");

    expect(output()).toHaveTextContent("It means hi");
    expect(
      screen.queryByRole("textbox", { name: "Refine the result" }),
    ).not.toBeInTheDocument();
  });
});
