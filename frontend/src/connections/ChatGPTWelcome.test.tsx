import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ChatGPTWelcome } from "./ChatGPTWelcome";

describe("ChatGPTWelcome", () => {
  it("should explain that the ChatGPT plan is in use", () => {
    render(<ChatGPTWelcome isOpen onDismiss={vi.fn()} />);

    const dialog = screen.getByRole("dialog", {
      name: "You're using your ChatGPT plan",
    });
    expect(dialog).toBeInTheDocument();
    expect(dialog).toHaveTextContent("ChatGPT settings");
  });

  it("should dismiss with the Got it button", async () => {
    const user = userEvent.setup();
    const onDismiss = vi.fn();
    render(<ChatGPTWelcome isOpen onDismiss={onDismiss} />);

    await user.click(screen.getByRole("button", { name: "Got it" }));

    expect(onDismiss).toHaveBeenCalledOnce();
  });

  it("should dismiss from the keyboard", async () => {
    const user = userEvent.setup();
    const onDismiss = vi.fn();
    render(<ChatGPTWelcome isOpen onDismiss={onDismiss} />);

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Got it" })).toHaveFocus();
    });
    await user.keyboard("{Enter}");

    expect(onDismiss).toHaveBeenCalledOnce();
  });

  it("should render nothing while closed", () => {
    render(<ChatGPTWelcome isOpen={false} onDismiss={vi.fn()} />);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
