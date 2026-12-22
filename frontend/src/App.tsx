import { Label, TextArea, TextField } from "react-aria-components";

export function App() {
  return (
    <main className="flex h-screen flex-col p-4">
      <TextField className="flex flex-1 flex-col gap-1">
        <Label className="text-sm font-medium text-content-muted">
          Source text
        </Label>
        <TextArea className="flex-1 resize-none rounded-md border border-border bg-surface-muted p-3 outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent" />
      </TextField>
    </main>
  );
}
