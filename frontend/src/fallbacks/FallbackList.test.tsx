import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  ana,
  fakeFallbacks,
  fakeModels,
  localOllama,
} from "../fakeApis";
import type { Fallback, FallbacksApi } from "./api";
import { FallbackList } from "./FallbackList";

const three: Fallback[] = [
  { provider: "ollama", model: "model-a" },
  { provider: "ollama", model: "model-b" },
  { provider: "chatgpt", model: "model-b" },
];

function renderList(
  overrides: Partial<FallbacksApi>,
  connections = [ana, localOllama],
) {
  const save = vi.fn<FallbacksApi["save"]>(() => Promise.resolve());
  render(
    <FallbackList
      api={fakeFallbacks({ save, ...overrides })}
      models={fakeModels()}
      connections={connections}
    />,
  );
  return { save, user: userEvent.setup() };
}

function rows() {
  return screen.getAllByRole("listitem").map((row) => row.textContent);
}

describe("FallbackList", () => {
  it("should add a model that is not in the list, from the keyboard", async () => {
    const { save, user } = renderList({
      list: () => Promise.resolve([{ provider: "chatgpt", model: "model-a" }]),
    });
    const add = await screen.findByRole("button", { name: "Add a fallback…" });

    add.focus();
    await user.keyboard("{Enter}");
    const group = screen.getByRole("group", { name: "New fallback" });
    expect(
      within(group).getByRole("button", { name: /Provider/ }),
    ).toHaveFocus();
    expect(
      await within(group).findByRole("button", { name: /Model B/ }),
    ).toBeVisible();
    within(group).getByRole("button", { name: "Add" }).focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: "Add a fallback…" }),
      ).toHaveFocus();
    });
    expect(save).toHaveBeenCalledExactlyOnceWith([
      { provider: "chatgpt", model: "model-a" },
      { provider: "chatgpt", model: "model-b" },
    ]);
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("should reorder from the keyboard and keep the focus on the row", async () => {
    const { save, user } = renderList({ list: () => Promise.resolve(three) });
    (
      await screen.findByRole("button", { name: "Move ChatGPT, model-b up" })
    ).focus();

    await user.keyboard("{Enter}");
    await waitFor(() => {
      expect(
        screen.getByRole("status"),
      ).toHaveTextContent("ChatGPT, model-b is now 2 of 3");
    });
    expect(
      screen.getByRole("button", { name: "Move ChatGPT, model-b up" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: "Move ChatGPT, model-b down" }),
      ).toHaveFocus();
    });
    expect(save).toHaveBeenLastCalledWith([three[2], three[0], three[1]]);
    expect(rows()[0]).toContain("ChatGPT, model-b");
  });

  it("should remove a fallback", async () => {
    const { save, user } = renderList({ list: () => Promise.resolve(three) });

    await user.click(
      await screen.findByRole("button", { name: "Remove Ollama, model-b" }),
    );

    await waitFor(() => {
      expect(rows()).toHaveLength(2);
    });
    expect(save).toHaveBeenCalledExactlyOnceWith([three[0], three[2]]);
    expect(
      screen.getByRole("button", { name: "Add a fallback…" }),
    ).toHaveFocus();
  });

  it("should say which fallback is skipped", async () => {
    renderList({ list: () => Promise.resolve(three) }, [
      { ...ana, status: "needs_sign_in" },
    ]);

    await screen.findAllByRole("listitem");

    expect(rows()[0]).toContain("not connected, skipped");
    expect(rows()[2]).toContain("not connected, skipped");
  });

  it("should keep the list when a change is not saved", async () => {
    const { user } = renderList({
      list: () => Promise.resolve(three),
      save: () => Promise.reject(new Error("It could not be saved.")),
    });

    await user.click(
      await screen.findByRole("button", { name: "Remove Ollama, model-a" }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "It could not be saved.",
    );
    expect(rows()).toHaveLength(3);
  });

  it("should offer to read the list again", async () => {
    const list = vi
      .fn<FallbacksApi["list"]>()
      .mockRejectedValueOnce(new Error("It could not be read."))
      .mockResolvedValue(three);
    const { user } = renderList({ list });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "It could not be read.",
    );

    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(await screen.findAllByRole("listitem")).toHaveLength(3);
  });
});
