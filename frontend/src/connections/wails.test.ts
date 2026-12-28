import { beforeEach, describe, expect, it, vi } from "vitest";
import { wailsConnectionsApi } from "./wails";

const service = vi.hoisted(() => ({
  List: vi.fn(),
  ConnectChatGPT: vi.fn(),
  EnableChatGPTPlanUsage: vi.fn(),
  CancelChatGPT: vi.fn(),
  SignOutChatGPT: vi.fn(),
  AcknowledgeChatGPTWelcome: vi.fn(),
  Use: vi.fn(),
}));

const ollama = vi.hoisted(() => ({ Connect: vi.fn(), Disconnect: vi.fn() }));

const events = vi.hoisted(() => ({ On: vi.fn() }));

const browser = vi.hoisted(() => ({ OpenURL: vi.fn() }));

vi.mock("@wailsio/runtime", () => ({ Browser: browser, Events: events }));
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ ConnectionsService: service, OllamaService: ollama }),
);

const dto = {
  id: "CONN001",
  provider: "chatgpt",
  label: "ana@example.com",
  status: "connected",
  active: true,
  chatgpt: { planUsage: "enabled", welcomePending: true },
};

describe("wailsConnectionsApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should list the connections Go sends", async () => {
    service.List.mockResolvedValue([dto]);

    await expect(wailsConnectionsApi.list()).resolves.toEqual([dto]);
  });

  it("should list nothing when Go sends null", async () => {
    service.List.mockResolvedValue(null);

    await expect(wailsConnectionsApi.list()).resolves.toEqual([]);
  });

  it("should treat values it does not know as not usable", async () => {
    service.List.mockResolvedValue([
      {
        ...dto,
        status: "paused",
        chatgpt: { planUsage: "unknown", welcomePending: false },
      },
    ]);

    await expect(wailsConnectionsApi.list()).resolves.toEqual([
      {
        ...dto,
        status: "needs_sign_in",
        chatgpt: { planUsage: "disabled", welcomePending: false },
      },
    ]);
  });

  it("should return the connection of a finished sign-in", async () => {
    service.ConnectChatGPT.mockResolvedValue({
      cancelled: false,
      connection: dto,
    });

    await expect(wailsConnectionsApi.connectChatGPT()).resolves.toEqual(dto);
  });

  it("should say that the user cancelled", async () => {
    service.ConnectChatGPT.mockResolvedValue({ cancelled: true });

    await expect(wailsConnectionsApi.connectChatGPT()).resolves.toBe("cancelled");
  });

  it("should reject a sign-in that ends with no connection", async () => {
    service.ConnectChatGPT.mockResolvedValue({ cancelled: false });

    await expect(wailsConnectionsApi.connectChatGPT()).rejects.toThrow(
      "Sign-in could not be completed.",
    );
  });

  it("should pass on the reason of a failed sign-in", async () => {
    service.ConnectChatGPT.mockRejectedValue(new Error("Access was not allowed."));

    await expect(wailsConnectionsApi.connectChatGPT()).rejects.toThrow(
      "Access was not allowed.",
    );
  });

  it("should enable plan usage through its own sign-in", async () => {
    service.EnableChatGPTPlanUsage.mockResolvedValue({
      cancelled: false,
      connection: dto,
    });

    await expect(wailsConnectionsApi.enableChatGPTPlanUsage()).resolves.toEqual(
      dto,
    );
    expect(service.ConnectChatGPT).not.toHaveBeenCalled();
  });

  it("should open the usage page of ChatGPT in the browser", async () => {
    await wailsConnectionsApi.openChatGPTUsage();

    expect(browser.OpenURL).toHaveBeenCalledExactlyOnceWith(
      "https://chatgpt.com/settings/usage",
    );
  });

  it("should cancel the sign-in in Go", async () => {
    await wailsConnectionsApi.cancelChatGPT();

    expect(service.CancelChatGPT).toHaveBeenCalledOnce();
  });

  it.each([
    { revoked: true, outcome: "revoked" },
    { revoked: false, outcome: "unconfirmed" },
  ])(
    "should say that a sign-out is $outcome",
    async ({ revoked, outcome }) => {
      service.SignOutChatGPT.mockResolvedValue({ revoked });

      await expect(
        wailsConnectionsApi.signOutChatGPT("CONN001"),
      ).resolves.toBe(outcome);
      expect(service.SignOutChatGPT).toHaveBeenCalledExactlyOnceWith("CONN001");
    },
  );

  it("should acknowledge the welcome of one connection", async () => {
    await wailsConnectionsApi.acknowledgeChatGPTWelcome("CONN001");

    expect(service.AcknowledgeChatGPTWelcome).toHaveBeenCalledExactlyOnceWith(
      "CONN001",
    );
  });

  it("should keep the status of a stopped Ollama", async () => {
    const stopped = {
      id: "ollama",
      provider: "ollama",
      label: "http://127.0.0.1:11434",
      status: "not_running",
      active: false,
    };
    service.List.mockResolvedValue([stopped]);

    await expect(wailsConnectionsApi.list()).resolves.toEqual([stopped]);
  });

  it("should connect, choose and disconnect Ollama in Go", async () => {
    await wailsConnectionsApi.connectOllama();
    await wailsConnectionsApi.activate("ollama");
    await wailsConnectionsApi.disconnectOllama();

    expect(ollama.Connect).toHaveBeenCalledOnce();
    expect(service.Use).toHaveBeenCalledExactlyOnceWith("ollama");
    expect(ollama.Disconnect).toHaveBeenCalledOnce();
  });

  it("should listen to changes made in any window", () => {
    const stop = vi.fn();
    const listener = vi.fn();
    events.On.mockReturnValue(stop);

    expect(wailsConnectionsApi.onChange(listener)).toBe(stop);
    expect(events.On).toHaveBeenCalledExactlyOnceWith(
      "state:changed",
      listener,
    );
  });
});
