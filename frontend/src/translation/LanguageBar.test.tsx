import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { neutral } from "../fakeApis";
import { LanguageBar } from "./LanguageBar";
import { useComposer } from "./useComposer";

function Languages() {
  return <LanguageBar composer={useComposer(neutral)} detected={undefined} />;
}

describe("LanguageBar", () => {
  it("should choose and swap the languages from the keyboard", async () => {
    const user = userEvent.setup();
    render(<Languages />);
    const from = screen.getByRole("button", { name: /From/ });

    await user.tab();
    expect(from).toHaveFocus();
    await user.keyboard("{Enter}{ArrowDown}{Enter}");
    expect(from).toHaveTextContent("Portuguese");
    await waitFor(() => {
      expect(from).toHaveFocus();
    });
    await user.tab();
    expect(screen.getByRole("button", { name: "Swap languages" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(from).toHaveTextContent("English (US)");
    expect(screen.getByRole("button", { name: /To$/ })).toHaveTextContent(
      "Portuguese",
    );
  });
});
