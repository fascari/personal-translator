import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { ConnectionsApi } from "./connections/api";

const connections: ConnectionsApi = {
  list: vi.fn(() => Promise.resolve([])),
  connectChatGPT: vi.fn(() => Promise.reject(new Error("not used"))),
  cancelChatGPT: vi.fn(() => Promise.resolve()),
  acknowledgeChatGPTWelcome: vi.fn(() => Promise.resolve()),
};

describe("App", () => {
  it("should expose the source text box with an accessible name", () => {
    render(<App connections={connections} />);

    expect(
      screen.getByRole("textbox", { name: "Source text" }),
    ).toBeInTheDocument();
  });

  it("should reach the source text box from the keyboard and accept typing", async () => {
    const user = userEvent.setup();
    render(<App connections={connections} />);

    await user.tab();
    await user.tab();
    const textbox = screen.getByRole("textbox", { name: "Source text" });
    expect(textbox).toHaveFocus();

    await user.keyboard("olá, mundo");
    expect(textbox).toHaveValue("olá, mundo");
  });
});
