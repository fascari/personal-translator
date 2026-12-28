import { useEffect, useRef } from "react";
import {
  Button,
  ListBox,
  ListBoxItem,
  Popover,
  Select,
  SelectValue,
} from "react-aria-components";
import type { ModelsApi } from "./api";
import { useModels } from "./useModels";

interface Props {
  api: ModelsApi;
  provider: string;
  /** The state of the connection. A change reads the models again. */
  status: string;
  /** The models could not be read. Keep the same function between renders. */
  onFailure: () => void;
}

const control =
  "flex min-w-0 items-center gap-1 rounded-md border border-border bg-surface-muted px-2 py-1 text-sm outline-none data-[disabled]:opacity-50 data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80 data-[pending]:opacity-50";

export function ModelSelector({ api, provider, status, onFailure }: Props) {
  const { list, isLoading, failure, reload, choose } = useModels(api, {
    provider,
    status,
    onFailure,
  });
  const trigger = useRef<HTMLButtonElement>(null);
  const hasRetried = useRef(false);
  const isListed = list !== null && list.models.length > 0;
  useEffect(() => {
    // The pressed button left the screen and took the focus with it.
    if (isListed && hasRetried.current && document.activeElement === document.body) {
      trigger.current?.focus();
    }
  }, [isListed]);

  if (list === null && failure === null) {
    return <span className="text-content-muted">Loading models…</span>;
  }
  if (!isListed) {
    return (
      <div className="flex min-w-0 items-center gap-2">
        <span role="status">{failure ?? "No models available."}</span>
        <Button
          aria-label="Try again to read the models"
          isPending={isLoading}
          onPress={() => {
            hasRetried.current = true;
            reload();
          }}
          className={`${control} shrink-0`}
        >
          Try again
        </Button>
      </div>
    );
  }
  return (
    <div className="flex min-w-0 items-center gap-2">
      <Select
        className="shrink-0"
        aria-label="Model"
        value={list.selected}
        onChange={(model) => {
          if (typeof model === "string") {
            void choose(model);
          }
        }}
        onOpenChange={(isOpen) => {
          if (isOpen) {
            reload();
          }
        }}
      >
        <Button ref={trigger} className={`${control} max-w-52`}>
          <SelectValue className="truncate" />
          <span aria-hidden="true" className="text-xs text-content-muted">
            ▾
          </span>
        </Button>
        <Popover
          placement="top start"
          className="max-h-72 min-w-(--trigger-width) overflow-y-auto rounded-lg border border-border bg-surface p-1 shadow-lg"
        >
          <ListBox items={list.models} className="outline-none">
            {({ name }) => (
              <ListBoxItem
                textValue={name}
                className="cursor-default rounded-md px-2 py-1 text-sm outline-none data-[focused]:bg-accent data-[focused]:text-on-accent data-[selected]:font-semibold"
              >
                {name}
              </ListBoxItem>
            )}
          </ListBox>
        </Popover>
      </Select>
      {failure !== null && <p role="alert">{failure}</p>}
    </div>
  );
}
