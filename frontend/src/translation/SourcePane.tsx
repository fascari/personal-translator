import { Button, Label, TextArea, TextField } from "react-aria-components";

const buttonBase =
  "flex items-center gap-2 rounded-md px-4 py-1.5 text-sm font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[focus-visible]:ring-offset-2 data-[focus-visible]:ring-offset-surface data-[hovered]:opacity-80 data-[disabled]:opacity-50 data-[pending]:opacity-50";
const primary = `${buttonBase} bg-accent text-on-accent`;
const secondary = `${buttonBase} border border-border bg-surface-muted`;

interface SourcePaneProps {
  text: string;
  onChange: (text: string) => void;
  onTranslate: () => void;
  isTranslating: boolean;
  hasResult: boolean;
}

export function SourcePane({
  text,
  onChange,
  onTranslate,
  isTranslating,
  hasResult,
}: SourcePaneProps) {
  return (
    <section
      aria-label="Source"
      className={`flex min-h-0 flex-col gap-2 px-4 pb-3 ${hasResult ? "basis-1/3" : "flex-1"}`}
    >
      <TextField
        value={text}
        onChange={onChange}
        onKeyDown={(event) => {
          if (event.metaKey && event.key === "Enter") {
            event.preventDefault();
            onTranslate();
          }
        }}
        className="flex min-h-0 flex-1 flex-col"
      >
        <Label className="sr-only">Source text</Label>
        <TextArea
          placeholder="Type or paste text"
          className="flex-1 resize-none rounded-md border border-border bg-surface-muted p-3 outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent"
        />
      </TextField>
      <div className="flex items-center justify-between">
        <p className="text-sm text-content-muted">
          Portuguese <span aria-hidden="true">→</span>
          <span className="sr-only">to</span> English (US)
        </p>
        <Button
          onPress={onTranslate}
          isDisabled={text.trim() === ""}
          isPending={isTranslating}
          className={hasResult ? secondary : primary}
        >
          {isTranslating ? "Translating…" : "Translate"}
          <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
            ⌘↩
          </kbd>
        </Button>
      </div>
    </section>
  );
}
