import { ConnectionsService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { ConnectionDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { Connection, ConnectionsApi } from "./api";

function toConnection(dto: ConnectionDTO): Connection {
  const connection: Connection = {
    id: dto.id,
    provider: dto.provider,
    label: dto.label,
    status: dto.status === "connected" ? "connected" : "needs_sign_in",
  };
  if (dto.chatgpt) {
    connection.chatgpt = {
      planUsage: dto.chatgpt.planUsage === "enabled" ? "enabled" : "disabled",
      welcomePending: dto.chatgpt.welcomePending,
    };
  }
  return connection;
}

export const wailsConnectionsApi: ConnectionsApi = {
  async list() {
    const listed = await ConnectionsService.List();
    return (listed ?? []).map(toConnection);
  },

  async connectChatGPT() {
    const result = await ConnectionsService.ConnectChatGPT();
    if (result.cancelled) {
      return "cancelled";
    }
    if (!result.connection) {
      throw new Error("Sign-in could not be completed. Try again.");
    }
    return toConnection(result.connection);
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
};
