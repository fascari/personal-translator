import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { fakeUpdates } from "../fakeApis";
import type { Update } from "./api";
import { UpdateNotice } from "./UpdateNotice";

function renderNotice(update: Update) {
  const calls = {
    install: vi.fn(() => Promise.resolve()),
    dismiss: vi.fn(() => Promise.resolve()),
    openDownloadPage: vi.fn(() => Promise.resolve()),
  };
  render(
    <UpdateNotice
      api={fakeUpdates({ state: () => Promise.resolve(update), ...calls })}
    />,
  );
  return { calls, user: userEvent.setup() };
}

const available: Update = { status: "available", version: "0.2.0" };

describe("UpdateNotice", () => {
  it.each<{ update: Update; text: string; buttons: string[] }>([
    { update: { status: "checking" }, text: "Checking for updates…", buttons: [] },
    {
      update: { status: "current", version: "0.1.0" },
      text: "You have the latest version, 0.1.0.",
      buttons: ["Close"],
    },
    {
      update: available,
      text: "Version 0.2.0 is available.",
      buttons: ["Later", "Update and Restart"],
    },
    {
      update: { status: "installing", version: "0.2.0" },
      text: "Installing version 0.2.0. The app will restart.",
      buttons: [],
    },
    {
      update: { status: "check_failed", message: "Try again in a moment." },
      text: "Try again in a moment.",
      buttons: ["Close"],
    },
    {
      update: {
        status: "install_failed",
        version: "0.2.0",
        message: "It could not be installed.",
      },
      text: "It could not be installed.",
      buttons: ["Open GitHub", "Later", "Try again"],
    },
  ])("should offer what fits $update.status", async ({ update, text, buttons }) => {
    renderNotice(update);

    expect(
      await screen.findByRole("region", { name: "Software update" }),
    ).toHaveTextContent(text);
    expect(
      screen.queryAllByRole("button").map((button) => button.textContent),
    ).toEqual(buttons);
  });

  it("should install from the keyboard", async () => {
    const { calls, user } = renderNotice(available);
    await screen.findByRole("region");

    await user.tab();
    await user.tab();
    expect(
      screen.getByRole("button", { name: "Update and Restart" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(calls.install).toHaveBeenCalledOnce();
    expect(calls.dismiss).not.toHaveBeenCalled();
  });

  it("should put the offer off without installing", async () => {
    const { calls, user } = renderNotice(available);

    await user.click(await screen.findByRole("button", { name: "Later" }));

    expect(calls.dismiss).toHaveBeenCalledOnce();
    expect(calls.install).not.toHaveBeenCalled();
  });

  it("should open the download page after a failure", async () => {
    const { calls, user } = renderNotice({
      status: "install_failed",
      version: "0.2.0",
      message: "It could not be installed.",
    });

    await user.click(await screen.findByRole("button", { name: "Open GitHub" }));

    expect(calls.openDownloadPage).toHaveBeenCalledOnce();
  });

  it("should announce an update found while the window is open", async () => {
    let update: Update = { status: "idle" };
    let announce: () => void = () => undefined;
    render(
      <UpdateNotice
        api={fakeUpdates({
          state: () => Promise.resolve(update),
          onChange: (listener) => {
            announce = listener;
            return () => undefined;
          },
        })}
      />,
    );
    const status = screen.getByRole("status");
    expect(status).toBeEmptyDOMElement();

    update = available;
    act(() => {
      announce();
    });

    expect(await screen.findByText("Version 0.2.0 is available.")).toBeVisible();
    expect(screen.getByRole("status")).toBe(status);
  });
});
