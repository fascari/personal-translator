import { Button } from "react-aria-components";
import type { Connection } from "./api";
import { ChatGPTLogo } from "./ChatGPTLogo";
import { rowButton } from "./rowStyles";

interface Props {
  connection: Connection;
  isSigningOut: boolean;
  isChanging: boolean;
  onSignOut: () => void;
  onUse: () => void;
}

export function ChatGPTRow({
  connection,
  isSigningOut,
  isChanging,
  onSignOut,
  onUse,
}: Props) {
  return (
    <li className="flex items-start gap-2 py-2">
      <ChatGPTLogo on="surface" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium">
          ChatGPT
          {connection.active && (
            <span className="font-normal text-content-muted"> Active</span>
          )}
        </span>
        <span className="text-sm break-words">{connection.label}</span>
        <span className="text-xs text-content-muted">
          {statusText(connection)}
        </span>
      </div>
      {!connection.active && (
        <Button
          aria-label="Use ChatGPT"
          onPress={onUse}
          isPending={isChanging}
          className={rowButton}
        >
          Use
        </Button>
      )}
      <Button
        onPress={onSignOut}
        isPending={isSigningOut}
        className={rowButton}
      >
        {isSigningOut ? "Signing out…" : "Sign out"}
      </Button>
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
