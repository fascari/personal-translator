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

export interface ConnectionsApi {
  list(): Promise<Connection[]>;
  connectChatGPT(): Promise<Connection | "cancelled">;
  cancelChatGPT(): Promise<void>;
  acknowledgeChatGPTWelcome(connectionId: string): Promise<void>;
}
