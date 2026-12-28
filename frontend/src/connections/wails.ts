import { Browser } from "@wailsio/runtime";
import {
  ConnectionsService,
  OllamaService,
} from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type {
  ConnectionDTO,
  SignInResult,
} from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import type { Connection, ConnectionsApi } from "./api";

const usagePage = "https://chatgpt.com/settings/usage";

const statuses = ["connected", "not_running"] as const;

function toConnection(dto: ConnectionDTO): Connection {
  const connection: Connection = {
    id: dto.id,
    provider: dto.provider,
    label: dto.label,
    status: statuses.find((known) => known === dto.status) ?? "needs_sign_in",
    active: dto.active,
  };
  if (dto.chatgpt) {
    connection.chatgpt = {
      planUsage: dto.chatgpt.planUsage === "enabled" ? "enabled" : "disabled",
      welcomePending: dto.chatgpt.welcomePending,
    };
  }
  return connection;
}

function toSignInOutcome(result: SignInResult): Connection | "cancelled" {
  if (result.cancelled) {
    return "cancelled";
  }
  if (!result.connection) {
    throw new Error("Sign-in could not be completed. Try again.");
  }
  return toConnection(result.connection);
}

export const wailsConnectionsApi: ConnectionsApi = {
  async list() {
    const listed = await ConnectionsService.List();
    return (listed ?? []).map(toConnection);
  },

  async connectChatGPT() {
    return toSignInOutcome(await ConnectionsService.ConnectChatGPT());
  },

  async enableChatGPTPlanUsage() {
    return toSignInOutcome(await ConnectionsService.EnableChatGPTPlanUsage());
  },

  async cancelChatGPT() {
    await ConnectionsService.CancelChatGPT();
  },

  async signOutChatGPT(connectionId) {
    const result = await ConnectionsService.SignOutChatGPT(connectionId);
    return result.revoked ? "revoked" : "unconfirmed";
  },

  async acknowledgeChatGPTWelcome(connectionId) {
    await ConnectionsService.AcknowledgeChatGPTWelcome(connectionId);
  },

  async openChatGPTUsage() {
    await Browser.OpenURL(usagePage);
  },

  async connectOllama() {
    await OllamaService.Connect();
  },

  async disconnectOllama() {
    await OllamaService.Disconnect();
  },

  async activate(provider) {
    await ConnectionsService.Use(provider);
  },

  onChange: onStateChange,
};
