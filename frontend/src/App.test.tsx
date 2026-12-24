import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { ConnectionsApi } from "./connections/api";
import type { TranslationApi } from "./translation/api";

const connections: ConnectionsApi = {
  list: vi.fn(() => Promise.resolve([])),
  connectChatGPT: vi.fn(() => Promise.reject(new Error("not used"))),
  cancelChatGPT: vi.fn(() => Promise.resolve()),
  signOutChatGPT: vi.fn(() => Promise.resolve("revoked" as const)),
  acknowledgeChatGPTWelcome: vi.fn(() => Promise.resolve()),
};

const translation: TranslationApi = {
  translate: vi.fn(() => Promise.reject(new Error("not used"))),
  copy: vi.fn(() => Promise.resolve()),
};

describe("App", () => {
  it("should expose the source text box with an accessible name", () => {
    render(<App connections={connections} translation={translation} />);

    expect(
      screen.getByRole("textbox", { name: "Source text" }),
    ).toBeInTheDocument();
  });

  it("should reach the source text box from the keyboard and accept typing", async () => {
    const user = userEvent.setup();
    render(<App connections={connections} translation={translation} />);

    await user.tab();
    await user.tab();
    const textbox = screen.getByRole("textbox", { name: "Source text" });
    expect(textbox).toHaveFocus();

    await user.keyboard("olá, mundo");
    expect(textbox).toHaveValue("olá, mundo");
  });

  it("should translate with the api it is given", async () => {
    const user = userEvent.setup();
    const translate = vi.fn(() =>
      Promise.resolve({ text: "Hi", provider: "ChatGPT", model: "Model A" }),
    );
    render(<App connections={connections} translation={{ ...translation, translate }} />);

    await user.type(screen.getByRole("textbox", { name: "Source text" }), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    expect(await screen.findByText("Hi")).toBeInTheDocument();
    expect(translate).toHaveBeenCalledExactlyOnceWith(
      "oi",
      expect.any(Function),
      expect.any(AbortSignal),
    );
  });

  it("should close the open menu on Esc before cancelling a translation", async () => {
    const user = userEvent.setup();
    const translate = vi.fn(() => new Promise<never>(() => undefined));
    render(
      <App
        connections={connections}
        translation={{ ...translation, translate }}
      />,
    );
    await user.type(screen.getByRole("textbox", { name: "Source text" }), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));
    await user.click(
      screen.getByRole("button", { name: "Account and connections" }),
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeInTheDocument();

    await user.keyboard("{Escape}");

    expect(
      screen.getByRole("button", { name: "Translate" }),
    ).toBeInTheDocument();
  });
});
