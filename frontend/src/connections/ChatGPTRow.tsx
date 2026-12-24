import { Button } from "react-aria-components";
import type { Connection } from "./api";
import { ChatGPTLogo } from "./ChatGPTLogo";

interface Props {
  connection: Connection;
  isSigningOut: boolean;
  onSignOut: () => void;
}

export function ChatGPTRow({ connection, isSigningOut, onSignOut }: Props) {
  return (
    <li className="flex items-start gap-2 py-2">
      <ChatGPTLogo on="surface" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium">ChatGPT</span>
        <span className="text-sm break-words">{connection.label}</span>
        <span className="text-xs text-content-muted">
          {statusText(connection)}
        </span>
      </div>
      {connection.status === "connected" && (
        <Button
          onPress={onSignOut}
          isPending={isSigningOut}
          className="shrink-0 rounded-md bg-surface-muted px-2 py-1 text-xs font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80 data-[pending]:opacity-50"
        >
          {isSigningOut ? "Signing out…" : "Sign out"}
        </Button>
      )}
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
