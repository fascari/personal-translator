export type PlanUsage = "enabled" | "disabled";

export interface ChatGPTDetails {
  planUsage: PlanUsage;
  welcomePending: boolean;
}

export interface Connection {
  id: string;
  provider: string;
  label: string;
  status: "connected" | "needs_sign_in" | "not_running";
  active: boolean;
  chatgpt?: ChatGPTDetails;
}

export type SignOutOutcome = "revoked" | "unconfirmed";

export interface ConnectionsApi {
  list(): Promise<Connection[]>;
  connectChatGPT(): Promise<Connection | "cancelled">;
  enableChatGPTPlanUsage(): Promise<Connection | "cancelled">;
  cancelChatGPT(): Promise<void>;
  signOutChatGPT(connectionId: string): Promise<SignOutOutcome>;
  acknowledgeChatGPTWelcome(connectionId: string): Promise<void>;
  openChatGPTUsage(): Promise<void>;
  connectOllama(): Promise<void>;
  disconnectOllama(): Promise<void>;
  activate(provider: string): Promise<void>;
  onChange(listener: () => void): () => void;
}
