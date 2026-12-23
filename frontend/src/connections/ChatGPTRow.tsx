import type { Connection } from "./api";
import { ChatGPTLogo } from "./ChatGPTLogo";

export function ChatGPTRow({ connection }: { connection: Connection }) {
  return (
    <li className="flex items-start gap-2 py-2">
      <ChatGPTLogo on="surface" />
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-sm font-medium">ChatGPT</span>
        <span className="text-sm break-words">{connection.label}</span>
        <span className="text-xs text-content-muted">
          {statusText(connection)}
        </span>
      </div>
    </li>
  );
}

function statusText(connection: Connection): string {
  if (connection.status === "needs_sign_in") {
    return "Sign-in needed";
  }
  return connection.chatgpt?.planUsage === "enabled"
    ? "ChatGPT plan usage is on"
    : "ChatGPT plan usage is off";
}
