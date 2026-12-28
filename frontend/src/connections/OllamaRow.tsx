import { Button } from "react-aria-components";
import type { Connection } from "./api";
import { rowButton } from "./rowStyles";

interface Props {
  connection: Connection | undefined;
  isChanging: boolean;
  onConnect: () => void;
  onDisconnect: () => void;
  onUse: () => void;
}

export function OllamaRow({
  connection,
  isChanging,
  onConnect,
  onDisconnect,
  onUse,
}: Props) {
  return (
    <li className="flex items-start gap-2 py-2">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium">
          Ollama
          {connection?.active === true && (
            <span className="font-normal text-content-muted"> Active</span>
          )}
        </span>
        {connection && (
          <span className="text-sm break-words">{connection.label}</span>
        )}
        <span className="text-xs text-content-muted">
          {statusText(connection)}
        </span>
      </div>
      {connection?.active === false && (
        <Button
          aria-label="Use Ollama"
          onPress={onUse}
          isPending={isChanging}
          className={rowButton}
        >
          Use
        </Button>
      )}
      <Button
        aria-label={connection ? "Disconnect Ollama" : "Connect Ollama"}
        onPress={connection ? onDisconnect : onConnect}
        isPending={isChanging}
        className={rowButton}
      >
        {connection ? "Disconnect" : "Connect"}
      </Button>
    </li>
  );
}

function statusText(connection: Connection | undefined): string {
  if (!connection) {
    return "Not connected";
  }
  return connection.status === "connected" ? "Running" : "Not running";
}
