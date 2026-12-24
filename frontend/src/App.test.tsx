import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { Connection, ConnectionsApi } from "./connections/api";
import { TranslationError } from "./translation/api";
import type { FailureKind, TranslationApi } from "./translation/api";

const connections: ConnectionsApi = {
  list: vi.fn(() => Promise.resolve([])),
  connectChatGPT: vi.fn(() => Promise.reject(new Error("not used"))),
  enableChatGPTPlanUsage: vi.fn(() => Promise.reject(new Error("not used"))),
  cancelChatGPT: vi.fn(() => Promise.resolve()),
  signOutChatGPT: vi.fn(() => Promise.resolve("revoked" as const)),
  acknowledgeChatGPTWelcome: vi.fn(() => Promise.resolve()),
  openChatGPTUsage: vi.fn(() => Promise.resolve()),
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

const ana: Connection = {
  id: "CONN001",
  provider: "chatgpt",
  label: "ana@example.com",
  status: "connected",
  chatgpt: { planUsage: "enabled", welcomePending: false },
};
const disconnected: Connection = { ...ana, status: "needs_sign_in" };
const planOff: Connection = {
  ...ana,
  chatgpt: { planUsage: "disabled", welcomePending: false },
};

function planBar() {
  return screen.findByRole("contentinfo", { name: "ChatGPT plan" });
}

function failing(kind: FailureKind): TranslationApi {
  return {
    ...translation,
    translate: () =>
      Promise.reject(new TranslationError({ kind, message: "Go said no." })),
  };
}

async function translate(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByRole("textbox", { name: "Source text" }), "oi");
  await user.click(screen.getByRole("button", { name: "Translate" }));
}

describe("App with a ChatGPT session", () => {
  it("should say that the plan is in use and open its usage from the keyboard", async () => {
    const user = userEvent.setup();
    const openUsage = vi.fn(() => Promise.resolve());
    render(
      <App
        connections={{
          ...connections,
          list: () => Promise.resolve([ana]),
          openChatGPTUsage: openUsage,
        }}
        translation={translation}
      />,
    );

    const bar = await planBar();
    expect(bar).toHaveTextContent("Using ChatGPT plan");
    expect(
      within(bar).queryByRole("button", { name: "Continue with ChatGPT" }),
    ).not.toBeInTheDocument();
    const usage = within(bar).getByRole("button", { name: "Manage usage" });
    await user.tab();
    await user.tab();
    await user.tab();
    expect(usage).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(openUsage).toHaveBeenCalledOnce();
  });

  it("should give the address when the browser does not open", async () => {
    const user = userEvent.setup();
    const openUsage = vi
      .fn<ConnectionsApi["openChatGPTUsage"]>()
      .mockRejectedValueOnce(new Error("no browser"))
      .mockResolvedValue();
    render(
      <App
        connections={{
          ...connections,
          list: () => Promise.resolve([ana]),
          openChatGPTUsage: openUsage,
        }}
        translation={translation}
      />,
    );

    await user.click(
      within(await planBar()).getByRole("button", { name: "Manage usage" }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "chatgpt.com/settings/usage",
    );
    await user.click(screen.getByRole("button", { name: "Manage usage" }));
    await waitFor(() => {
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });

  it("should ask for a first sign-in when no account was ever connected", async () => {
    const user = userEvent.setup();
    render(
      <App
        connections={connections}
        translation={failing("sign_in_required")}
      />,
    );
    await planBar();

    await translate(user);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Sign in to ChatGPT to translate.",
    );
  });

  it("should offer to read the connections again from the keyboard", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockRejectedValueOnce(new Error("locked"))
      .mockResolvedValue([disconnected]);
    render(
      <App connections={{ ...connections, list }} translation={translation} />,
    );
    const bar = await planBar();
    expect(bar).toHaveTextContent("The connections could not be read.");

    within(bar).getByRole("button", { name: "Try again" }).focus();
    await user.keyboard("{Enter}");

    expect(
      await within(bar).findByRole("button", { name: "Continue with ChatGPT" }),
    ).toHaveFocus();
  });

  it("should not take the focus when the first listing arrives", async () => {
    render(<App connections={connections} translation={translation} />);

    await planBar();

    expect(document.body).toHaveFocus();
  });

  it("should notice a disconnection even when it failed before the first listing", async () => {
    const user = userEvent.setup();
    let finishListing: (listed: Connection[]) => void = () => undefined;
    let fail: (reason: Error) => void = () => undefined;
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishListing = resolve;
        }),
      )
      .mockResolvedValue([disconnected]);
    render(
      <App
        connections={{ ...connections, list }}
        translation={{
          ...translation,
          translate: () =>
            new Promise((_resolve, reject) => {
              fail = reject;
            }),
        }}
      />,
    );
    await translate(user);
    finishListing([ana]);
    expect(await planBar()).toHaveTextContent("Using ChatGPT plan");

    fail(new TranslationError({ kind: "sign_in_required", message: "No." }));

    expect(
      await within(await planBar()).findByRole("button", {
        name: "Continue with ChatGPT",
      }),
    ).toBeInTheDocument();
  });

  it("should not blame the session for a request older than the sign-in", async () => {
    const user = userEvent.setup();
    let fail: (reason: Error) => void = () => undefined;
    render(
      <App
        connections={{
          ...connections,
          list: vi
            .fn<ConnectionsApi["list"]>()
            .mockResolvedValueOnce([disconnected])
            .mockResolvedValue([ana]),
          connectChatGPT: () => Promise.resolve(ana),
        }}
        translation={{
          ...translation,
          translate: () =>
            new Promise((_resolve, reject) => {
              fail = reject;
            }),
        }}
      />,
    );
    const bar = await planBar();
    await translate(user);
    await user.click(
      within(bar).getByRole("button", { name: "Continue with ChatGPT" }),
    );
    await waitFor(() => {
      expect(bar).toHaveTextContent("Using ChatGPT plan");
    });

    fail(new TranslationError({ kind: "sign_in_required", message: "No." }));

    expect(
      await screen.findByText("The result appears here"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should lead a disconnected account back to the sign-in and clear the reason after it", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockResolvedValueOnce([ana])
      .mockResolvedValue([disconnected]);
    render(
      <App
        connections={{
          ...connections,
          list,
          connectChatGPT: () => Promise.resolve(ana),
        }}
        translation={failing("sign_in_required")}
      />,
    );
    const bar = await planBar();
    expect(bar).toHaveTextContent("Using ChatGPT plan");

    await translate(user);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Your ChatGPT session ended. Sign in again to translate.",
    );
    const signIn = await within(bar).findByRole("button", {
      name: "Continue with ChatGPT",
    });
    await user.tab();
    expect(signIn).toHaveFocus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(bar).toHaveTextContent("Using ChatGPT plan");
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Source text" })).toHaveValue(
      "oi",
    );
  });

  it("should turn plan usage on through its own sign-in", async () => {
    const user = userEvent.setup();
    const connect = vi.fn(() => Promise.resolve(planOff));
    const enable = vi.fn(() => Promise.resolve(ana));
    render(
      <App
        connections={{
          ...connections,
          list: () => Promise.resolve([planOff]),
          connectChatGPT: connect,
          enableChatGPTPlanUsage: enable,
        }}
        translation={failing("not_enabled")}
      />,
    );
    const bar = await planBar();
    expect(bar).toHaveTextContent("ChatGPT plan usage is off");
    await translate(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Turn on ChatGPT plan usage to translate.",
    );

    await user.click(
      within(bar).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    await waitFor(() => {
      expect(bar).toHaveTextContent("Using ChatGPT plan");
    });
    expect(enable).toHaveBeenCalledOnce();
    expect(connect).not.toHaveBeenCalled();
  });

  it("should make Manage usage the action of the usage limit, with nothing to buy", async () => {
    const user = userEvent.setup();
    const openUsage = vi.fn(() => Promise.resolve());
    render(
      <App
        connections={{
          ...connections,
          list: () => Promise.resolve([ana]),
          openChatGPTUsage: openUsage,
        }}
        translation={failing("usage_limit")}
      />,
    );
    await planBar();

    await translate(user);

    const output = screen.getByRole("region", { name: "Result" });
    expect(await within(output).findByRole("alert")).toHaveTextContent(
      "Usage limit reached",
    );
    expect(within(output).getByText("ChatGPT")).toBeInTheDocument();
    expect(within(output).getAllByRole("button")).toHaveLength(1);
    await user.tab();
    expect(
      within(output).getByRole("button", { name: "Manage usage" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(openUsage).toHaveBeenCalledOnce();
    expect(document.body).not.toHaveTextContent(/buy|credits/i);
  });

  it("should explain an account that may not use its plan without a sign-in", async () => {
    const user = userEvent.setup();
    render(
      <App
        connections={{ ...connections, list: () => Promise.resolve([ana]) }}
        translation={failing("not_allowed")}
      />,
    );
    await planBar();

    await translate(user);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "ChatGPT plan usage isn't available for this account, workspace or region.",
    );
    expect(
      screen.queryByRole("button", { name: "Continue with ChatGPT" }),
    ).not.toBeInTheDocument();
  });

  it("should keep the account and the message of a temporary failure", async () => {
    const user = userEvent.setup();
    render(
      <App
        connections={{ ...connections, list: () => Promise.resolve([ana]) }}
        translation={failing("other")}
      />,
    );
    const bar = await planBar();

    await translate(user);

    expect(await screen.findByRole("alert")).toHaveTextContent("Go said no.");
    expect(bar).toHaveTextContent("Using ChatGPT plan");
  });

  it("should wait for the browser, keep the focus and let the user cancel", async () => {
    const user = userEvent.setup();
    let finish: (outcome: "cancelled") => void = () => undefined;
    render(
      <App
        connections={{
          ...connections,
          connectChatGPT: () =>
            new Promise((resolve) => {
              finish = resolve;
            }),
          cancelChatGPT: () => {
            finish("cancelled");
            return Promise.resolve();
          },
        }}
        translation={translation}
      />,
    );
    const bar = await planBar();
    expect(bar).toHaveTextContent("Use your ChatGPT plan to translate");
    within(bar).getByRole("button", { name: "Continue with ChatGPT" }).focus();

    await user.keyboard("{Enter}");
    expect(bar).toHaveTextContent("Waiting for you in the browser…");
    expect(within(bar).getByRole("button", { name: "Cancel" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(
      await within(bar).findByRole("button", { name: "Continue with ChatGPT" }),
    ).toHaveFocus();
  });

  it("should say why a sign-in failed", async () => {
    const user = userEvent.setup();
    render(
      <App
        connections={{
          ...connections,
          list: () => Promise.resolve([disconnected]),
          connectChatGPT: () => Promise.reject(new Error("It took too long.")),
        }}
        translation={translation}
      />,
    );
    const bar = await planBar();
    expect(bar).toHaveTextContent("ChatGPT needs you to sign in");

    await user.click(
      within(bar).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    expect(await within(bar).findByRole("alert")).toHaveTextContent(
      "It took too long.",
    );
  });
});
