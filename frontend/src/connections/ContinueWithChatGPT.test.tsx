import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ContinueWithChatGPT } from "./ContinueWithChatGPT";

describe("ContinueWithChatGPT", () => {
  it("should be named and work from the keyboard", async () => {
    const user = userEvent.setup();
    const onPress = vi.fn();
    render(<ContinueWithChatGPT onPress={onPress} />);
    const button = screen.getByRole("button", { name: "Continue with ChatGPT" });

    await user.tab();
    expect(button).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(onPress).toHaveBeenCalledOnce();
  });
});
