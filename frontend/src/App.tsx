import { Label, TextArea, TextField } from "react-aria-components";
import type { ConnectionsApi } from "./connections/api";
import { ConnectionsMenu } from "./connections/ConnectionsMenu";

export function App({ connections }: { connections: ConnectionsApi }) {
  return (
    <main className="flex h-screen flex-col gap-2 p-4">
      <header className="flex justify-end">
        <ConnectionsMenu api={connections} />
      </header>
      <TextField className="flex flex-1 flex-col gap-1">
        <Label className="text-sm font-medium text-content-muted">
          Source text
        </Label>
        <TextArea className="flex-1 resize-none rounded-md border border-border bg-surface-muted p-3 outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent" />
      </TextField>
    </main>
  );
}
