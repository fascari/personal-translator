import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { App } from "./App";

describe("App", () => {
  it("should expose the source text box with an accessible name", () => {
    render(<App />);

    expect(
      screen.getByRole("textbox", { name: "Source text" }),
    ).toBeInTheDocument();
  });

  it("should reach the source text box from the keyboard and accept typing", async () => {
    const user = userEvent.setup();
    render(<App />);

    await user.tab();
    const textbox = screen.getByRole("textbox", { name: "Source text" });
    expect(textbox).toHaveFocus();

    await user.keyboard("olá, mundo");
    expect(textbox).toHaveValue("olá, mundo");
  });
});
