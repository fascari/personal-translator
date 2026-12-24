export type PlanUsage = "enabled" | "disabled";

export interface ChatGPTDetails {
  planUsage: PlanUsage;
  welcomePending: boolean;
}

export interface Connection {
  id: string;
  provider: string;
  label: string;
  status: "connected" | "needs_sign_in";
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
}
