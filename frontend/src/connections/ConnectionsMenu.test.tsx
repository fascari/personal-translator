import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ana, fakeConnections, inactive, localOllama } from "../fakeApis";
import type { Connection, ConnectionsApi, SignOutOutcome } from "./api";
import { ConnectionsMenu } from "./ConnectionsMenu";
import { useConnections } from "./useConnections";

function Menu({
  api,
  onOpenSettings = () => undefined,
}: {
  api: ConnectionsApi;
  onOpenSettings?: () => void;
}) {
  return (
    <ConnectionsMenu
      state={useConnections(api)}
      userName="ana Souza"
      onOpenSettings={onOpenSettings}
    />
  );
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((onResolve, onReject) => {
    resolve = onResolve;
    reject = onReject;
  });
  return { promise, resolve, reject };
}

async function openMenu(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    screen.getByRole("button", { name: "Account and connections" }),
  );
  return screen.findByRole("dialog", { name: "Account and connections" });
}

describe("ConnectionsMenu", () => {
  it("should offer Continue with ChatGPT when nothing is connected", async () => {
    const user = userEvent.setup();
    render(<Menu api={fakeConnections()} />);

    const menu = await openMenu(user);

    expect(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    ).toBeInTheDocument();
  });

  it("should open from the keyboard", async () => {
    const user = userEvent.setup();
    render(<Menu api={fakeConnections()} />);

    await user.tab();
    expect(
      screen.getByRole("button", { name: "Account and connections" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("dialog", { name: "Account and connections" }),
    ).toBeInTheDocument();
  });

  it("should start the sign-in from the keyboard", async () => {
    const user = userEvent.setup();
    const connect = vi.fn(() => Promise.resolve(ana));
    render(<Menu api={fakeConnections({ connectChatGPT: connect })} />);

    await user.tab();
    await user.keyboard("{Enter}");
    await screen.findByRole("dialog", { name: "Account and connections" });
    await user.tab();
    expect(
      screen.getByRole("button", { name: "Continue with ChatGPT" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(connect).toHaveBeenCalledOnce();
  });

  it("should close on Escape and return focus to the trigger", async () => {
    const user = userEvent.setup();
    render(<Menu api={fakeConnections()} />);
    await openMenu(user);

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: "Account and connections" }),
      ).toHaveFocus();
    });
  });

  it("should close on Escape after another provider is chosen", async () => {
    const user = userEvent.setup();
    let listed = [ana, inactive(localOllama)];
    let finish: () => void = () => undefined;
    const api = fakeConnections({
      list: vi
        .fn(
          () =>
            new Promise<typeof listed>((resolve) => {
              finish = () => {
                resolve(listed);
              };
            }),
        )
        .mockResolvedValueOnce(listed)
        .mockResolvedValueOnce(listed),
    });
    render(<Menu api={api} />);
    const menu = await openMenu(user);
    await user.click(
      await within(menu).findByRole("button", { name: "Use Ollama" }),
    );
    listed = [inactive(ana), localOllama];
    await act(() => {
      finish();
      return Promise.resolve();
    });
    await within(menu).findByRole("button", { name: "Use ChatGPT" });

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  it("should show the account email and plan usage state of a connection", async () => {
    const user = userEvent.setup();
    render(
      <Menu api={fakeConnections({ list: () => Promise.resolve([ana]) })} />,
    );

    const menu = await openMenu(user);

    expect(await within(menu).findByText("ana@example.com")).toBeInTheDocument();
    expect(within(menu).getByText("ChatGPT plan usage is on")).toBeInTheDocument();
    expect(
      within(menu).queryByRole("button", { name: "Continue with ChatGPT" }),
    ).not.toBeInTheDocument();
  });

  it("should say when plan usage is not enabled", async () => {
    const user = userEvent.setup();
    const withoutPlan: Connection = {
      ...ana,
      chatgpt: { planUsage: "disabled", welcomePending: false },
    };
    render(
      <Menu
        api={fakeConnections({ list: () => Promise.resolve([withoutPlan]) })}
      />,
    );

    const menu = await openMenu(user);

    expect(
      await within(menu).findByText("ChatGPT plan usage is off"),
    ).toBeInTheDocument();
  });

  it("should ask to sign in again when the connection needs it", async () => {
    const user = userEvent.setup();
    const needsSignIn: Connection = { ...ana, status: "needs_sign_in" };
    render(
      <Menu
        api={fakeConnections({ list: () => Promise.resolve([needsSignIn]) })}
      />,
    );

    const menu = await openMenu(user);

    expect(await within(menu).findByText("Sign-in needed")).toBeInTheDocument();
    expect(
      within(menu).getByRole("button", { name: "Sign out" }),
    ).toBeInTheDocument();
    expect(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    ).toBeInTheDocument();
  });

  it("should connect through Continue with ChatGPT and show the account", async () => {
    const user = userEvent.setup();
    const connect = vi.fn(() => Promise.resolve(ana));
    render(<Menu api={fakeConnections({ connectChatGPT: connect })} />);
    const menu = await openMenu(user);

    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    expect(await within(menu).findByText("ana@example.com")).toBeInTheDocument();
    expect(connect).toHaveBeenCalledOnce();
  });

  it("should cancel the sign-in from the keyboard", async () => {
    const user = userEvent.setup();
    const signIn = deferred<Connection | "cancelled">();
    const cancel = vi.fn(() => {
      signIn.resolve("cancelled");
      return Promise.resolve();
    });
    render(
      <Menu
        api={fakeConnections({
          connectChatGPT: () => signIn.promise,
          cancelChatGPT: cancel,
        })}
      />,
    );
    const menu = await openMenu(user);
    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );
    expect(
      await within(menu).findByText("Waiting for you in the browser…"),
    ).toBeInTheDocument();

    await user.tab();
    expect(within(menu).getByRole("button", { name: "Cancel" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(cancel).toHaveBeenCalledOnce();
    const again = await within(menu).findByRole("button", {
      name: "Continue with ChatGPT",
    });
    expect(within(menu).queryByRole("alert")).not.toBeInTheDocument();
    await user.tab();
    expect(again).toHaveFocus();
  });

  it("should show the account when the cancel came too late", async () => {
    const user = userEvent.setup();
    const signIn = deferred<Connection>();
    const cancel = vi.fn(() => {
      signIn.resolve(ana);
      return Promise.resolve();
    });
    render(
      <Menu
        api={fakeConnections({
          connectChatGPT: () => signIn.promise,
          cancelChatGPT: cancel,
        })}
      />,
    );
    const menu = await openMenu(user);
    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    await user.click(within(menu).getByRole("button", { name: "Cancel" }));

    expect(await within(menu).findByText("ana@example.com")).toBeInTheDocument();
  });

  it("should keep waiting until the sign-in really ends", async () => {
    const user = userEvent.setup();
    const signIn = deferred<Connection>();
    const cancel = vi
      .fn<ConnectionsApi["cancelChatGPT"]>()
      .mockRejectedValueOnce(new Error("not delivered"))
      .mockResolvedValue();
    render(
      <Menu
        api={fakeConnections({
          connectChatGPT: () => signIn.promise,
          cancelChatGPT: cancel,
        })}
      />,
    );
    const menu = await openMenu(user);
    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    await user.click(within(menu).getByRole("button", { name: "Cancel" }));
    await user.click(within(menu).getByRole("button", { name: "Cancel" }));
    expect(cancel).toHaveBeenCalledTimes(2);
    expect(
      within(menu).getByText("Waiting for you in the browser…"),
    ).toBeInTheDocument();
    signIn.reject(new Error("Sign-in could not be completed. Try again."));

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "Sign-in could not be completed. Try again.",
    );
  });

  it("should show the account once after signing in again", async () => {
    const user = userEvent.setup();
    const needsSignIn: Connection = { ...ana, status: "needs_sign_in" };
    render(
      <Menu
        api={fakeConnections({ list: () => Promise.resolve([needsSignIn]) })}
      />,
    );
    const menu = await openMenu(user);

    await user.click(
      await within(menu).findByRole("button", { name: "Continue with ChatGPT" }),
    );

    expect(
      await within(menu).findByText("ChatGPT plan usage is on"),
    ).toBeInTheDocument();
    expect(within(menu).getAllByText("ana@example.com")).toHaveLength(1);
  });

  it("should say that the connections could not be read and try again from the keyboard", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockRejectedValueOnce(new Error("The connections could not be read."))
      .mockResolvedValueOnce([ana]);
    render(<Menu api={fakeConnections({ list })} />);
    const menu = await openMenu(user);

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "The connections could not be read.",
    );
    expect(
      within(menu).queryByRole("button", { name: "Continue with ChatGPT" }),
    ).not.toBeInTheDocument();
    await user.tab();
    expect(within(menu).getByRole("button", { name: "Try again" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(await within(menu).findByText("ana@example.com")).toBeInTheDocument();
    expect(within(menu).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should show why the sign-in failed", async () => {
    const user = userEvent.setup();
    const api = fakeConnections({
      connectChatGPT: () =>
        Promise.reject(new Error("The sign-in took too long and was closed. Try again.")),
    });
    render(<Menu api={api} />);
    const menu = await openMenu(user);

    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "The sign-in took too long and was closed. Try again.",
    );
    expect(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    ).toBeEnabled();
  });

  it("should show the welcome once after the first sign-in with plan usage on", async () => {
    const user = userEvent.setup();
    const firstSignIn: Connection = {
      ...ana,
      chatgpt: { planUsage: "enabled", welcomePending: true },
    };
    const acknowledge = vi.fn(() => Promise.resolve());
    const api = fakeConnections({
      connectChatGPT: () => Promise.resolve(firstSignIn),
      acknowledgeChatGPTWelcome: acknowledge,
    });
    render(<Menu api={api} />);
    const menu = await openMenu(user);

    await user.click(
      within(menu).getByRole("button", { name: "Continue with ChatGPT" }),
    );
    const welcome = await screen.findByRole("dialog", {
      name: "You're using your ChatGPT plan",
    });
    await user.click(within(welcome).getByRole("button", { name: "Got it" }));

    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: "You're using your ChatGPT plan" }),
      ).not.toBeInTheDocument();
    });
    expect(acknowledge).toHaveBeenCalledExactlyOnceWith("CONN001");
  });

  it("should not show the welcome for an account that already saw it", async () => {
    const user = userEvent.setup();
    render(
      <Menu api={fakeConnections({ list: () => Promise.resolve([ana]) })} />,
    );
    const menu = await openMenu(user);
    expect(await within(menu).findByText("ana@example.com")).toBeInTheDocument();

    expect(
      screen.queryByRole("dialog", { name: "You're using your ChatGPT plan" }),
    ).not.toBeInTheDocument();
  });

  it("should notice an expired session when it opens again", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockResolvedValueOnce([ana])
      .mockResolvedValue([{ ...ana, status: "needs_sign_in" }]);
    render(<Menu api={fakeConnections({ list })} />);

    const menu = await openMenu(user);

    expect(
      await within(menu).findByRole("button", {
        name: "Continue with ChatGPT",
      }),
    ).toBeInTheDocument();
    expect(within(menu).getByText("Sign-in needed")).toBeInTheDocument();
  });

  it("should sign out from the keyboard and offer to continue again", async () => {
    const user = userEvent.setup();
    const signedOut = deferred<SignOutOutcome>();
    const signOut = vi.fn(() => signedOut.promise);
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockResolvedValueOnce([ana])
      .mockResolvedValueOnce([ana])
      .mockResolvedValue([]);
    render(<Menu api={fakeConnections({ list, signOutChatGPT: signOut })} />);
    const menu = await openMenu(user);
    await within(menu).findByText("ana@example.com");

    await user.tab();
    expect(within(menu).getByRole("button", { name: "Sign out" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(await within(menu).findByText("Signing out…")).toBeInTheDocument();
    await user.keyboard("{Enter}");
    signedOut.resolve("revoked");

    const again = await within(menu).findByRole("button", {
      name: "Continue with ChatGPT",
    });
    expect(signOut).toHaveBeenCalledExactlyOnceWith("CONN001");
    expect(within(menu).queryByText("ana@example.com")).not.toBeInTheDocument();
    expect(within(menu).queryByRole("alert")).not.toBeInTheDocument();
    await user.tab();
    expect(again).toHaveFocus();
  });

  it("should tell when ChatGPT did not confirm the sign-out", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockResolvedValueOnce([ana])
      .mockResolvedValueOnce([ana])
      .mockResolvedValue([]);
    render(
      <Menu
        api={fakeConnections({
          list,
          signOutChatGPT: () => Promise.resolve("unconfirmed"),
        })}
      />,
    );
    const menu = await openMenu(user);

    await user.click(
      await within(menu).findByRole("button", { name: "Sign out" }),
    );

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "You are signed out on this Mac, but ChatGPT did not confirm it. To make sure, disconnect Personal Translator in ChatGPT settings.",
    );
    expect(within(menu).queryByText("ana@example.com")).not.toBeInTheDocument();
  });

  it("should keep the account when the sign-out fails", async () => {
    const user = userEvent.setup();
    render(
      <Menu
        api={fakeConnections({
          list: () => Promise.resolve([ana]),
          signOutChatGPT: () =>
            Promise.reject(
              new Error("Sign-out could not be completed. Try again."),
            ),
        })}
      />,
    );
    const menu = await openMenu(user);

    await user.click(
      await within(menu).findByRole("button", { name: "Sign out" }),
    );

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "Sign-out could not be completed. Try again.",
    );
    expect(within(menu).getByText("ana@example.com")).toBeInTheDocument();
    expect(
      within(menu).getByRole("button", { name: "Sign out" }),
    ).toBeInTheDocument();
  });

  it("should not bring back an account listed before the sign-out", async () => {
    const user = userEvent.setup();
    const stale = deferred<Connection[]>();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockResolvedValueOnce([ana])
      .mockReturnValueOnce(stale.promise)
      .mockResolvedValue([]);
    render(<Menu api={fakeConnections({ list })} />);
    const trigger = screen.getByRole("button", {
      name: "Account and connections",
    });
    await waitFor(() => {
      expect(list).toHaveBeenCalledOnce();
    });
    await user.click(trigger);
    const menu = await screen.findByRole("dialog", {
      name: "Account and connections",
    });
    await waitFor(() => {
      expect(list).toHaveBeenCalledTimes(2);
    });

    await user.click(within(menu).getByRole("button", { name: "Sign out" }));
    await within(menu).findByRole("button", { name: "Continue with ChatGPT" });
    stale.resolve([ana]);
    await stale.promise;

    await waitFor(() => {
      expect(list).toHaveBeenCalledTimes(3);
    });
    expect(within(menu).queryByText("ana@example.com")).not.toBeInTheDocument();
  });

  it("should show the local user and open Settings from the keyboard", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    render(<Menu api={fakeConnections()} onOpenSettings={open} />);
    expect(
      screen.getByRole("button", { name: "Account and connections" }),
    ).toHaveTextContent("A");

    const menu = await openMenu(user);
    expect(within(menu).getByText("ana Souza")).toBeInTheDocument();
    within(menu).getByRole("button", { name: "Settings…" }).focus();
    await user.keyboard("{Enter}");

    expect(open).toHaveBeenCalledOnce();
  });

  it("should connect Ollama from the keyboard", async () => {
    const user = userEvent.setup();
    let listed = [ana];
    const connectOllama = vi.fn(() => {
      listed = [ana, inactive(localOllama)];
      return Promise.resolve();
    });
    render(
      <Menu
        api={fakeConnections({
          list: () => Promise.resolve(listed),
          connectOllama,
        })}
      />,
    );
    const menu = await openMenu(user);

    (
      await within(menu).findByRole("button", { name: "Connect Ollama" })
    ).focus();
    await user.keyboard("{Enter}");

    expect(
      await within(menu).findByRole("button", { name: "Use Ollama" }),
    ).toBeInTheDocument();
    expect(within(menu).getByText("Running")).toBeInTheDocument();
    expect(connectOllama).toHaveBeenCalledOnce();
  });

  it("should switch between connected providers", async () => {
    const user = userEvent.setup();
    let listed = [ana, inactive(localOllama)];
    const activate = vi.fn(() => {
      listed = [inactive(ana), localOllama];
      return Promise.resolve();
    });
    render(
      <Menu
        api={fakeConnections({ list: () => Promise.resolve(listed), activate })}
      />,
    );
    const menu = await openMenu(user);
    expect(
      within(menu).queryByRole("button", { name: "Use ChatGPT" }),
    ).not.toBeInTheDocument();

    (await within(menu).findByRole("button", { name: "Use Ollama" })).focus();
    await user.keyboard("{Enter}");

    expect(
      await within(menu).findByRole("button", { name: "Use ChatGPT" }),
    ).toBeInTheDocument();
    expect(activate).toHaveBeenCalledExactlyOnceWith("ollama");
  });

  it("should say that Ollama stopped and let the user disconnect it", async () => {
    const user = userEvent.setup();
    const disconnectOllama = vi.fn(() => Promise.resolve());
    render(
      <Menu
        api={fakeConnections({
          list: () =>
            Promise.resolve([{ ...localOllama, status: "not_running" }]),
          disconnectOllama,
        })}
      />,
    );
    const menu = await openMenu(user);

    expect(await within(menu).findByText("Not running")).toBeInTheDocument();
    within(menu).getByRole("button", { name: "Disconnect Ollama" }).focus();
    await user.keyboard("{Enter}");

    expect(disconnectOllama).toHaveBeenCalledOnce();
  });

  it("should say why Ollama could not be connected", async () => {
    const user = userEvent.setup();
    render(
      <Menu
        api={fakeConnections({
          connectOllama: () => Promise.reject(new Error("Open Ollama first.")),
        })}
      />,
    );
    const menu = await openMenu(user);

    await user.click(
      await within(menu).findByRole("button", { name: "Connect Ollama" }),
    );

    expect(await within(menu).findByRole("alert")).toHaveTextContent(
      "Open Ollama first.",
    );
  });

  it("should leave the ChatGPT welcome for when ChatGPT is active", async () => {
    const pending: Connection = {
      ...ana,
      chatgpt: { planUsage: "enabled", welcomePending: true },
    };
    let listed = [inactive(pending), localOllama];
    const list = vi.fn(() => Promise.resolve(listed));
    const api = fakeConnections({ list });
    render(<Menu api={api} />);
    await waitFor(() => {
      expect(list).toHaveBeenCalledOnce();
    });
    await act(() => Promise.resolve());
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    listed = [pending, inactive(localOllama)];
    await act(() => api.activate("chatgpt"));

    expect(
      await screen.findByRole("dialog", {
        name: "You're using your ChatGPT plan",
      }),
    ).toBeInTheDocument();
  });
});
