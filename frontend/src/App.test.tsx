import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { Connection, ConnectionsApi } from "./connections/api";
import {
  ana,
  fakeConnections,
  fakeHistory,
  fakeModels,
  fakePanel,
  fakeProfiles,
  fakeSettings,
  fakeUpdates,
  inactive,
  localOllama,
  neutral,
  savedSettings,
  twoModels,
  twoProfiles,
} from "./fakeApis";
import type { PanelContent } from "./panel/api";
import type { ProfilesApi } from "./profiles/api";
import { TranslationError } from "./translation/api";
import type { FailureKind, TranslationApi } from "./translation/api";

const updates = fakeUpdates();
const panel = fakePanel();

const history = fakeHistory();
const models = fakeModels();
const profiles = fakeProfiles();
const settings = fakeSettings();
const connections = fakeConnections({ list: () => Promise.resolve([ana]) });

const translation: TranslationApi = {
  translate: vi.fn(() => Promise.reject(new Error("not used"))),
  copy: vi.fn(() => Promise.resolve()),
};

describe("App", () => {
  it("should offer an update in the main window", async () => {
    render(
      <App panel={panel}
        history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={connections}
        translation={translation}
        updates={fakeUpdates({
          state: () =>
            Promise.resolve({ status: "available", version: "0.2.0" }),
        })}
      />,
    );

    expect(
      await screen.findByRole("button", { name: "Update and Restart" }),
    ).toBeVisible();
  });

  it("should expose the source text box with an accessible name", () => {
    render(<App panel={panel} updates={updates} history={history} models={models} profiles={profiles} settings={settings} connections={connections} translation={translation} />);

    expect(
      screen.getByRole("textbox", { name: "Source text" }),
    ).toBeInTheDocument();
  });

  it("should reach the source text box from the keyboard and accept typing", async () => {
    const user = userEvent.setup();
    render(<App panel={panel} updates={updates} history={history} models={models} profiles={profiles} settings={settings} connections={connections} translation={translation} />);

    await screen.findByRole("button", { name: /Voice/ });
    await user.tab();
    expect(screen.getByRole("button", { name: "History" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("radio", { name: "Translate" })).toHaveFocus();
    await user.tab();
    await user.tab();
    expect(screen.getByRole("button", { name: /Voice/ })).toHaveFocus();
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
    render(<App panel={panel} updates={updates} history={history} models={models} profiles={profiles} settings={settings} connections={connections} translation={{ ...translation, translate }} />);

    await user.type(screen.getByRole("textbox", { name: "Source text" }), "oi");
    await user.click(screen.getByRole("button", { name: "Translate" }));

    expect(await screen.findByText("Hi")).toBeInTheDocument();
    expect(translate).toHaveBeenCalledExactlyOnceWith(
      {
        operation: "translate",
        tone: "casual",
        sourceLanguage: "pt-BR",
        targetLanguage: "en-US",
        profileId: "builtin:neutral",
        text: "oi",
      },
      expect.any(Function),
      expect.any(AbortSignal),
    );
  });

  it("should close the open menu on Esc before cancelling a translation", async () => {
    const user = userEvent.setup();
    const translate = vi.fn(() => new Promise<never>(() => undefined));
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
    await within(bar).findByRole("button", { name: /Model A/ });
    screen.getByRole("textbox", { name: "Source text" }).focus();
    await user.tab();
    expect(screen.getByRole("button", { name: /From/ })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Swap languages" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: /To$/ })).toHaveFocus();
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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

  it("should offer to read the connections again from the keyboard", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockRejectedValueOnce(new Error("locked"))
      .mockResolvedValue([disconnected]);
    render(
      <App panel={panel} updates={updates} history={history} models={models} profiles={profiles} settings={settings} connections={{ ...connections, list }} translation={translation} />,
    );
    const bar = await screen.findByRole("contentinfo", { name: "Connections" });
    expect(bar).toHaveTextContent("The connections could not be read.");

    within(bar).getByRole("button", { name: "Try again" }).focus();
    await user.keyboard("{Enter}");

    expect(
      await within(bar).findByRole("button", { name: "Continue with ChatGPT" }),
    ).toHaveFocus();
  });

  it("should not take the focus when the first listing arrives", async () => {
    render(<App panel={panel} updates={updates} history={history} models={models} profiles={profiles} settings={settings} connections={connections} translation={translation} />);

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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={{
          ...connections,
          list: () => Promise.resolve([disconnected]),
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
    expect(bar).toHaveTextContent("ChatGPT needs you to sign in");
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
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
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

describe("App without a chosen provider", () => {
  it("should offer both providers and start with ChatGPT from the keyboard", async () => {
    const user = userEvent.setup();
    const connect = vi.fn(() => Promise.resolve(ana));
    const activate = vi.fn(() => Promise.resolve());
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({ connectChatGPT: connect, activate })}
        translation={translation}
      />,
    );
    const choice = await screen.findByRole("region", {
      name: "Choose what translates your text",
    });
    expect(
      within(choice).getByRole("button", { name: "Use Ollama (local)" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Source text" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("contentinfo", { name: "ChatGPT plan" })).not.toBeInTheDocument();

    await user.tab();
    await user.tab();
    expect(
      within(choice).getByRole("button", { name: "Continue with ChatGPT" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("textbox", { name: "Source text" }),
    ).toHaveFocus();
    expect(connect).toHaveBeenCalledOnce();
    expect(activate).not.toHaveBeenCalled();
  });

  it("should start with Ollama and no account", async () => {
    const user = userEvent.setup();
    let listed: Connection[] = [];
    const connectOllama = vi.fn(() => {
      listed = [localOllama];
      return Promise.resolve();
    });
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          connectOllama,
        })}
        translation={translation}
      />,
    );

    await screen.findByRole("button", { name: "Use Ollama (local)" });
    await user.tab();
    await user.tab();
    await user.tab();
    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("textbox", { name: "Source text" }),
    ).toHaveFocus();
    expect(connectOllama).toHaveBeenCalledOnce();
  });

  it("should say why Ollama could not be used and keep the choice", async () => {
    const user = userEvent.setup();
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          connectOllama: () =>
            Promise.reject(new Error("Ollama isn't running at this address.")),
        })}
        translation={translation}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Use Ollama (local)" }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Ollama isn't running at this address.",
    );
    expect(
      screen.getByRole("button", { name: "Continue with ChatGPT" }),
    ).toBeInTheDocument();
  });

  it("should use a provider that is still connected without connecting again", async () => {
    const user = userEvent.setup();
    const connect = vi.fn(() => Promise.resolve(ana));
    const activate = vi.fn(() => Promise.resolve());
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve([inactive(ana)]),
          connectChatGPT: connect,
          activate,
        })}
        translation={translation}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Continue with ChatGPT" }),
    );

    await waitFor(() => {
      expect(activate).toHaveBeenCalledExactlyOnceWith("chatgpt");
    });
    expect(connect).not.toHaveBeenCalled();
  });

  it("should use an Ollama that is still connected without connecting again", async () => {
    const user = userEvent.setup();
    const connectOllama = vi.fn(() => Promise.resolve());
    const activate = vi.fn(() => Promise.resolve());
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve([inactive(localOllama)]),
          connectOllama,
          activate,
        })}
        translation={translation}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Use Ollama (local)" }),
    );

    await waitFor(() => {
      expect(activate).toHaveBeenCalledExactlyOnceWith("ollama");
    });
    expect(connectOllama).not.toHaveBeenCalled();
  });

  it("should not let a late sign-in replace the provider chosen meanwhile", async () => {
    const user = userEvent.setup();
    let finish: (account: Connection) => void = () => undefined;
    let listed: Connection[] = [];
    const activate = vi.fn(() => Promise.resolve());
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          connectChatGPT: () =>
            new Promise((resolve) => {
              finish = resolve;
            }),
          connectOllama: () => {
            listed = [localOllama];
            return Promise.resolve();
          },
          activate,
        })}
        translation={translation}
      />,
    );
    await user.click(
      await screen.findByRole("button", { name: "Continue with ChatGPT" }),
    );
    await user.click(
      screen.getByRole("button", { name: "Account and connections" }),
    );
    await user.click(screen.getByRole("button", { name: "Connect Ollama" }));
    await screen.findByRole("button", { name: "Disconnect Ollama" });

    finish(inactive(ana));

    expect(
      await screen.findByRole("button", { name: "Use ChatGPT" }),
    ).toBeInTheDocument();
    expect(activate).not.toHaveBeenCalled();
  });

  it("should wait for the browser and let the user cancel", async () => {
    const user = userEvent.setup();
    let finish: (outcome: "cancelled") => void = () => undefined;
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          connectChatGPT: () =>
            new Promise((resolve) => {
              finish = resolve;
            }),
          cancelChatGPT: () => {
            finish("cancelled");
            return Promise.resolve();
          },
        })}
        translation={translation}
      />,
    );
    await user.click(
      await screen.findByRole("button", { name: "Continue with ChatGPT" }),
    );
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();

    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("button", { name: "Continue with ChatGPT" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Choose what translates your text" }),
    ).toHaveFocus();
  });

  it("should keep the text while another provider is chosen", async () => {
    const user = userEvent.setup();
    let listed = [ana];
    let announce: () => void = () => undefined;
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          onChange: (listener) => {
            announce = listener;
            return () => undefined;
          },
        })}
        translation={translation}
      />,
    );
    await planBar();
    await user.type(
      screen.getByRole("textbox", { name: "Source text" }),
      "oi",
    );

    listed = [];
    act(() => {
      announce();
    });
    await screen.findByRole("button", { name: "Use Ollama (local)" });
    listed = [localOllama];
    act(() => {
      announce();
    });

    expect(
      await screen.findByRole("textbox", { name: "Source text" }),
    ).toHaveValue("oi");
  });
});

describe("App with Ollama", () => {
  it.each<{ kind: FailureKind; text: string }>([
    { kind: "not_running", text: "Nothing answered at http://127.0.0.1:11434" },
    { kind: "no_model", text: "ollama pull <model>" },
  ])("should explain $kind and never mention ChatGPT", async ({ kind, text }) => {
    const user = userEvent.setup();
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve([localOllama]),
        })}
        translation={failing(kind)}
      />,
    );
    await screen.findByRole("textbox", { name: "Source text" });
    await waitFor(() => {
      expect(screen.queryByRole("contentinfo", { name: "ChatGPT plan" })).not.toBeInTheDocument();
    });

    await translate(user);

    expect(await screen.findByRole("alert")).toHaveTextContent(text);
    expect(document.body).not.toHaveTextContent(/chatgpt/i);
  });

  it("should not mention ChatGPT when the connections cannot be read again", async () => {
    const user = userEvent.setup();
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: vi
            .fn<ConnectionsApi["list"]>()
            .mockResolvedValueOnce([localOllama])
            .mockRejectedValue(new Error("locked")),
        })}
        translation={failing("not_running")}
      />,
    );
    await translate(user);
    await screen.findByRole("alert");

    expect(document.body).not.toHaveTextContent(/chatgpt/i);
    expect(screen.queryByRole("contentinfo", { name: "ChatGPT plan" })).not.toBeInTheDocument();
  });

  it("should clear the failure of the last provider after a switch", async () => {
    const user = userEvent.setup();
    let listed = [localOllama];
    let announce: () => void = () => undefined;
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          onChange: (listener) => {
            announce = listener;
            return () => undefined;
          },
        })}
        translation={failing("not_running")}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: "Account and connections" }),
    );
    await screen.findByRole("button", { name: "Disconnect Ollama" });
    await user.keyboard("{Escape}");
    await translate(user);
    await screen.findByRole("alert");

    listed = [ana];
    act(() => {
      announce();
    });

    await planBar();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should not bring an old failure back after switching twice", async () => {
    const user = userEvent.setup();
    let listed = [localOllama];
    const api = fakeConnections({ list: () => Promise.resolve(listed) });
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={api}
        translation={failing("not_running")}
      />,
    );
    await translate(user);
    await screen.findByText("Ollama isn't running");

    listed = [ana];
    await act(() => api.activate("chatgpt"));
    await planBar();
    listed = [localOllama];
    await act(() => api.activate("ollama"));
    await waitFor(() => {
      expect(screen.queryByRole("contentinfo", { name: "ChatGPT plan" })).not.toBeInTheDocument();
    });

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should stop a translation when its provider is disconnected", async () => {
    const user = userEvent.setup();
    let listed = [localOllama];
    let request: AbortSignal | undefined;
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({
          list: () => Promise.resolve(listed),
          disconnectOllama: () => {
            listed = [];
            return Promise.resolve();
          },
        })}
        translation={{
          ...translation,
          translate: (_text, _onDelta, signal) => {
            request = signal;
            return new Promise(() => undefined);
          },
        }}
      />,
    );
    await translate(user);
    await user.click(
      screen.getByRole("button", { name: "Account and connections" }),
    );
    expect(request?.aborted).toBe(false);

    await user.click(
      await screen.findByRole("button", { name: "Disconnect Ollama" }),
    );

    await waitFor(() => {
      expect(request?.aborted).toBe(true);
    });
  });
});

describe("App with a failure older than the first listing", () => {
  it.each([
    { name: "a switch to Ollama", next: localOllama },
    { name: "a new sign-in", next: ana },
  ])("should clear it after $name", async ({ next }) => {
    const user = userEvent.setup();
    let finishListing: (listed: Connection[]) => void = () => undefined;
    let listed = [disconnected];
    const first = new Promise<Connection[]>((resolve) => {
      finishListing = resolve;
    });
    const list = vi
      .fn<ConnectionsApi["list"]>()
      .mockReturnValueOnce(first)
      .mockReturnValueOnce(first)
      .mockImplementation(() => Promise.resolve(listed));
    const api = fakeConnections({ list });
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={api}
        translation={failing("sign_in_required")}
      />,
    );
    await translate(user);
    await screen.findByRole("alert");
    finishListing(listed);
    const signIn = await within(await planBar()).findByRole("button", {
      name: "Continue with ChatGPT",
    });
    expect(screen.getByRole("alert")).toBeInTheDocument();

    listed = [next];
    if (next === ana) {
      await user.click(signIn);
    }
    await act(() => api.activate(next.provider));

    await waitFor(() => {
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });
});

describe("App and Settings", () => {
  it("should show the saved name, follow its changes and open the window", async () => {
    const user = userEvent.setup();
    let announce: () => void = () => undefined;
    let displayName = "Ana Souza";
    const open = vi.fn(() => Promise.resolve());
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={profiles}
        settings={fakeSettings({
          load: () => Promise.resolve({ ...savedSettings, displayName }),
          open,
          onChange: (listener) => {
            announce = listener;
            return () => undefined;
          },
        })}
        connections={connections}
        translation={translation}
      />,
    );
    const trigger = screen.getByRole("button", {
      name: "Account and connections",
    });
    await waitFor(() => {
      expect(trigger).toHaveTextContent("A");
    });

    displayName = "Zeca";
    act(() => {
      announce();
    });
    await waitFor(() => {
      expect(trigger).toHaveTextContent("Z");
    });
    await user.click(trigger);
    await user.click(screen.getByRole("button", { name: "Settings…" }));

    expect(open).toHaveBeenCalledOnce();
  });
});

describe("App with a model selector", () => {
  it("should follow the active connection", async () => {
    let listed = [ana, inactive(localOllama)];
    const api = fakeConnections({ list: () => Promise.resolve(listed) });
    const list = vi.fn((provider: string) =>
      Promise.resolve({
        models: [{ id: `${provider}-1`, name: `${provider} one` }],
        selected: `${provider}-1`,
      }),
    );
    render(
      <App panel={panel} updates={updates} history={history}
        models={fakeModels({ list })}
        profiles={profiles}
        settings={settings}
        connections={api}
        translation={translation}
      />,
    );
    expect(
      await within(await planBar()).findByRole("button", {
        name: /chatgpt one/,
      }),
    ).toBeInTheDocument();

    listed = [inactive(ana), localOllama];
    await act(() => api.activate("ollama"));

    expect(
      await within(
        await screen.findByRole("contentinfo", { name: "Model" }),
      ).findByRole("button", { name: /ollama one/ }),
    ).toBeInTheDocument();
    expect(document.body).not.toHaveTextContent(/chatgpt/i);
    expect(list.mock.calls).toEqual([["chatgpt"], ["ollama"]]);
  });

  it("should lead back to the sign-in when the models show that it ended", async () => {
    let listed = [ana];
    const list = vi.fn(() => {
      listed = [disconnected];
      return Promise.reject(new Error("The models could not be read."));
    });
    render(
      <App panel={panel} updates={updates} history={history}
        models={fakeModels({ list })}
        profiles={profiles}
        settings={settings}
        connections={fakeConnections({ list: () => Promise.resolve(listed) })}
        translation={translation}
      />,
    );

    expect(
      await within(await planBar()).findByRole("button", {
        name: "Continue with ChatGPT",
      }),
    ).toBeInTheDocument();
    expect(list).toHaveBeenCalledOnce();
  });

  it.each<{ name: string; before: Connection; after: Connection }>([
    {
      name: "Ollama starts",
      before: { ...localOllama, status: "not_running" },
      after: localOllama,
    },
    {
      name: "the address of Ollama changes",
      before: localOllama,
      after: { ...localOllama, label: "http://127.0.0.1:18434" },
    },
  ])("should read the models again when $name", async ({ before, after }) => {
    let listed = [before];
    const api = fakeConnections({ list: () => Promise.resolve(listed) });
    const list = vi
      .fn(() => Promise.resolve(twoModels))
      .mockResolvedValueOnce({
        models: [{ id: "old", name: "Old model" }],
        selected: "old",
      });
    render(
      <App panel={panel} updates={updates} history={history}
        models={fakeModels({ list })}
        profiles={profiles}
        settings={settings}
        connections={api}
        translation={translation}
      />,
    );
    await screen.findByRole("button", { name: /Old model/ });

    listed = [after];
    await act(() => api.activate("ollama"));

    expect(
      await screen.findByRole("button", { name: /Model A/ }),
    ).toBeInTheDocument();
    expect(list).toHaveBeenCalledTimes(2);
  });

  it.each([
    { name: "a sign-in is needed", account: disconnected },
    { name: "plan usage is off", account: planOff },
  ])("should ask for no models while $name", async ({ account }) => {
    const list = vi.fn(() => Promise.resolve(twoModels));
    render(
      <App panel={panel} updates={updates} history={history}
        models={fakeModels({ list })}
        profiles={profiles}
        settings={settings}
        connections={{
          ...connections,
          list: () => Promise.resolve([account]),
        }}
        translation={translation}
      />,
    );

    await within(await planBar()).findByRole("button", {
      name: "Continue with ChatGPT",
    });

    expect(list).not.toHaveBeenCalled();
  });
});

describe("App with profiles", () => {
  const done = { text: "Hi", provider: "ChatGPT", model: "Model A" };

  function renderWith(api: ProfilesApi, translateApi = translation) {
    render(
      <App panel={panel} updates={updates} history={history}
        models={models}
        profiles={api}
        settings={settings}
        connections={connections}
        translation={translateApi}
      />,
    );
  }

  /** Keeps the chosen profile, as Go does. */
  function rememberingProfiles() {
    let selected = neutral.id;
    return fakeProfiles({
      list: () => Promise.resolve({ ...twoProfiles, selected }),
      choose: (id) => {
        selected = id;
        return Promise.resolve();
      },
    });
  }

  async function choose(
    user: ReturnType<typeof userEvent.setup>,
    control: RegExp,
    option: string,
  ) {
    await user.click(await screen.findByRole("button", { name: control }));
    await user.click(screen.getByRole("option", { name: option }));
  }

  it("should send the defaults of the chosen profile", async () => {
    const user = userEvent.setup();
    const run = vi.fn(() => Promise.resolve(done));
    renderWith(rememberingProfiles(), { ...translation, translate: run });
    await choose(user, /Tone/, "Professional");

    await choose(user, /Voice/, "Ana's voice");
    await user.type(
      screen.getByRole("textbox", { name: "Source text" }),
      "I has a question",
    );
    await user.click(screen.getByRole("button", { name: "Improve" }));

    expect(run).toHaveBeenCalledExactlyOnceWith(
      {
        operation: "improve",
        tone: "formal",
        sourceLanguage: "en-US",
        targetLanguage: "en-US",
        profileId: "PROFILE001",
        text: "I has a question",
      },
      expect.any(Function),
      expect.any(AbortSignal),
    );
  });

  it("should send a tone chosen over the default of the profile", async () => {
    const user = userEvent.setup();
    const run = vi.fn(() => Promise.resolve(done));
    renderWith(fakeProfiles(), { ...translation, translate: run });

    await choose(user, /Tone/, "Professional");
    await translate(user);

    expect(run).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ tone: "professional" }),
      expect.any(Function),
      expect.any(AbortSignal),
    );
  });

  it("should return to the last profile when the choice is refused", async () => {
    const user = userEvent.setup();
    renderWith(
      fakeProfiles({ choose: () => Promise.reject(new Error("Try later.")) }),
    );

    await choose(user, /Voice/, "Ana's voice");

    expect(await screen.findByRole("alert")).toHaveTextContent("Try later.");
    expect(screen.getByRole("button", { name: /Voice/ })).toHaveTextContent(
      "Neutral",
    );
  });

  it("should save quick choices in order and keep the last one", async () => {
    const user = userEvent.setup();
    const finish: (() => void)[] = [];
    const save = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish.push(resolve);
        }),
    );
    renderWith(fakeProfiles({ choose: save }));

    await choose(user, /Voice/, "Ana's voice");
    await choose(user, /Voice/, "Neutral");
    await choose(user, /Voice/, "Ana's voice");
    expect(save).toHaveBeenCalledTimes(1);
    await act(async () => {
      finish[0]?.();
      await Promise.resolve();
    });

    await waitFor(() => {
      expect(save).toHaveBeenCalledTimes(2);
    });
    expect(screen.getByRole("button", { name: /Voice/ })).toHaveTextContent(
      "Ana's voice",
    );
  });

  it("should send nothing until the profiles are read", async () => {
    const user = userEvent.setup();
    const list = vi
      .fn<ProfilesApi["list"]>()
      .mockRejectedValueOnce(new Error("The profiles could not be read."))
      .mockResolvedValue(twoProfiles);
    renderWith(fakeProfiles({ list }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The profiles could not be read.",
    );
    await user.type(screen.getByRole("textbox", { name: "Source text" }), "oi");
    expect(screen.getByRole("button", { name: "Translate" })).toBeDisabled();

    screen
      .getByRole("button", { name: "Try again to read the profiles" })
      .focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Voice/ })).toHaveFocus();
    });
    expect(screen.getByRole("button", { name: "Translate" })).toBeEnabled();
  });

  it("should drop the refusal of a local-only profile once another is chosen", async () => {
    const user = userEvent.setup();
    renderWith(rememberingProfiles(), failing("local_only"));
    await planBar();
    await translate(user);
    expect(await screen.findByRole("alert")).toHaveTextContent("Go said no.");

    await choose(user, /Voice/, "Ana's voice");

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("should choose the operation, the voice and the tone from the keyboard", async () => {
    const user = userEvent.setup();
    renderWith(rememberingProfiles());
    await screen.findByRole("button", { name: /Voice/ });

    await user.tab();
    await user.tab();
    await user.keyboard("{ArrowRight}{Enter}");
    expect(screen.getByRole("radio", { name: "Improve" })).toBeChecked();
    await user.tab();
    await user.tab();
    await user.keyboard("{Enter}{ArrowDown}{Enter}");
    expect(screen.getByRole("button", { name: /Voice/ })).toHaveTextContent(
      "Ana's voice",
    );
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Voice/ })).toHaveFocus();
    });
    await user.tab();
    await user.keyboard("{Enter}{ArrowUp}{Enter}");

    expect(screen.getByRole("button", { name: /Tone/ })).toHaveTextContent(
      "Professional",
    );
  });

  it("should hide the tone for Explain", async () => {
    const user = userEvent.setup();
    renderWith(fakeProfiles());
    expect(screen.getByRole("button", { name: /Tone/ })).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Explain" }));

    expect(
      screen.queryByRole("button", { name: /Tone/ }),
    ).not.toBeInTheDocument();
  });

  it("should take over the text, choices and result of the quick panel", async () => {
    let send: (content: PanelContent) => void = () => undefined;
    const list = vi.fn(() => Promise.resolve({ entries: [], hasMore: false }));
    render(
      <App
        updates={updates}
        history={fakeHistory({ list })}
        models={models}
        profiles={profiles}
        settings={settings}
        connections={connections}
        translation={translation}
        panel={fakePanel({
          onContent: (listener) => {
            send = listener;
            return () => undefined;
          },
        })}
      />,
    );
    await screen.findByRole("button", { name: /Voice/ });
    await userEvent.click(screen.getByRole("button", { name: "History" }));
    await waitFor(() => {
      expect(list).toHaveBeenCalled();
    });
    const listed = list.mock.calls.length;

    act(() => {
      send({
        draft: {
          operation: "improve",
          tone: "formal",
          sourceLanguage: "en-US",
          targetLanguage: "en-US",
          source: "they is here",
        },
        result: {
          request: {
            operation: "improve",
            text: "they is here",
            sourceLanguage: "en-US",
            targetLanguage: "en-US",
          },
          translation: {
            text: "They are here",
            provider: "Ollama",
            model: "Model B",
          },
        },
      });
    });

    expect(screen.getByRole("textbox", { name: "Source text" })).toHaveValue(
      "they is here",
    );
    expect(screen.getByRole("radio", { name: "Improve" })).toBeChecked();
    expect(screen.getByRole("button", { name: /Formal/ })).toBeVisible();
    expect(screen.getByText("Ollama, Model B")).toBeVisible();
    await waitFor(() => {
      expect(list.mock.calls.length).toBeGreaterThan(listed);
    });

    act(() => {
      send({
        draft: {
          operation: "improve",
          tone: "casual",
          sourceLanguage: undefined,
          targetLanguage: "en-US",
          source: "xyz",
        },
        result: {
          request: {
            operation: "explain",
            text: "xy",
            sourceLanguage: undefined,
            targetLanguage: "en-US",
          },
          translation: {
            text: "Two letters",
            provider: "Ollama",
            model: "Model B",
          },
        },
      });
    });

    expect(screen.getByRole("textbox", { name: "Source text" })).toHaveValue(
      "xyz",
    );
    expect(screen.queryByText("Ollama, Model B")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("radio", { name: "Explain" }));
    expect(screen.getByText("Two letters")).toBeVisible();
  });
});
