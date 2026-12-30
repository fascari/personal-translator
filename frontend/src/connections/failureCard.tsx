import type { Failure } from "../translation/api";
import { ChatGPTFailureCard } from "./ChatGPTFailureCard";
import { OllamaFailureCard } from "./OllamaFailureCard";
import type { ConnectionsState } from "./useConnections";

/** Answers null for a failure that only needs its message. */
export function failureCard({ kind }: Failure, state: ConnectionsState) {
  switch (kind) {
    case "other":
    case "local_only":
      return null;
    case "not_running":
    case "no_model":
      return (
        <OllamaFailureCard failure={kind} address={state.ollama?.label} />
      );
    default:
      return (
        <ChatGPTFailureCard
          failure={kind}
          hasAccount={state.chatgpt !== undefined}
          onManageUsage={() => void state.manageUsage()}
        />
      );
  }
}
