import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { fakeModels, twoModels } from "../fakeApis";
import type { ModelList, ModelsApi } from "./api";
import { ModelSelector } from "./ModelSelector";

const ignoreFailure = () => undefined;

function Selector({ api }: { api: ModelsApi }) {
  return (
    <ModelSelector
      api={api}
      provider="ollama"
      status="connected"
      onFailure={ignoreFailure}
    />
  );
}

function selector(name: RegExp) {
  return screen.findByRole("button", { name });
}

describe("ModelSelector", () => {
  it("should choose a model from the keyboard", async () => {
    const user = userEvent.setup();
    const choose = vi.fn(() => Promise.resolve());
    render(<Selector api={fakeModels({ choose })} />);
    const trigger = await selector(/Model A.*Model/);

    await user.tab();
    expect(trigger).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(
      await screen.findByRole("option", { name: "Model A" }),
    ).toHaveAttribute("aria-selected", "true");
    await user.keyboard("{ArrowDown}{Enter}");

    await waitFor(async () => {
      expect(await selector(/Model B/)).toHaveFocus();
    });
    expect(choose).toHaveBeenCalledExactlyOnceWith("ollama", "model-b");
  });

  it("should show models added since the last time it was open", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ModelsApi["list"]>()
      .mockResolvedValueOnce(twoModels)
      .mockResolvedValue({
        ...twoModels,
        models: [...twoModels.models, { id: "model-c", name: "Model C" }],
      });
    render(<Selector api={fakeModels({ list })} />);

    await user.click(await selector(/Model A/));

    expect(
      await screen.findByRole("option", { name: "Model C" }),
    ).toBeInTheDocument();
  });

  it("should keep a choice made while the list was read again", async () => {
    const user = userEvent.setup();
    let finish: (list: ModelList) => void = () => undefined;
    const list = vi
      .fn<ModelsApi["list"]>()
      .mockResolvedValueOnce(twoModels)
      .mockReturnValue(
        new Promise((resolve) => {
          finish = resolve;
        }),
      );
    render(<Selector api={fakeModels({ list })} />);
    await user.click(await selector(/Model A/));
    await user.click(await screen.findByRole("option", { name: "Model B" }));

    await act(() => {
      finish(twoModels);
      return Promise.resolve();
    });

    expect(await selector(/Model B/)).toBeInTheDocument();
  });

  it("should return to the last model when the choice is not saved", async () => {
    const user = userEvent.setup();
    render(
      <Selector api={fakeModels({
          choose: () => Promise.reject(new Error("Not saved.")),
        })} />,
    );
    await user.click(await selector(/Model A/));
    await user.click(await screen.findByRole("option", { name: "Model B" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Not saved.");
    expect(await selector(/Model A/)).toBeInTheDocument();
  });

  it("should ignore a list read while a choice is being saved", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => undefined;
    const choose = () =>
      new Promise<void>((resolve) => {
        finish = resolve;
      });
    render(<Selector api={fakeModels({ choose })} />);
    await user.click(await selector(/Model A/));
    await user.click(await screen.findByRole("option", { name: "Model B" }));

    await user.click(await selector(/Model B/));
    await user.keyboard("{Escape}");
    await act(() => {
      finish();
      return Promise.resolve();
    });

    expect(await selector(/Model B/)).toBeInTheDocument();
  });

  it("should return to the saved model when two choices fail", async () => {
    const user = userEvent.setup();
    const models = [...twoModels.models, { id: "model-c", name: "Model C" }];
    const refusals: (() => void)[] = [];
    const choose = vi.fn(
      () =>
        new Promise<void>((_, reject) => {
          refusals.push(() => {
            reject(new Error("Not saved."));
          });
        }),
    );
    const list = () => Promise.resolve({ ...twoModels, models });
    render(<Selector api={fakeModels({ list, choose })} />);
    await user.click(await selector(/Model A/));
    await user.click(await screen.findByRole("option", { name: "Model B" }));
    await user.click(await selector(/Model B/));
    await user.click(await screen.findByRole("option", { name: "Model C" }));
    expect(choose).toHaveBeenCalledOnce();

    refusals[0]?.();
    await waitFor(() => {
      expect(choose).toHaveBeenCalledTimes(2);
    });
    expect(await selector(/Model C/)).toBeInTheDocument();
    refusals[1]?.();

    expect(await screen.findByRole("alert")).toHaveTextContent("Not saved.");
    expect(await selector(/Model A/)).toBeInTheDocument();
  });

  it.each<{ name: string; first: () => Promise<ModelList>; text: string }>([
    {
      name: "a failure",
      first: () => Promise.reject(new Error("Go could not read them.")),
      text: "Go could not read them.",
    },
    {
      name: "an empty list",
      first: () => Promise.resolve({ models: [], selected: "" }),
      text: "No models available.",
    },
  ])("should read the models again after $name", async ({ first, text }) => {
    const user = userEvent.setup();
    const list = vi
      .fn<ModelsApi["list"]>()
      .mockImplementationOnce(first)
      .mockResolvedValue(twoModels);
    render(<Selector api={fakeModels({ list })} />);
    expect(await screen.findByText(text)).toBeInTheDocument();

    await user.tab();
    expect(
      screen.getByRole("button", { name: "Try again to read the models" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    await waitFor(async () => {
      expect(await selector(/Model A/)).toHaveFocus();
    });
  });
});
