import { useEffect, useRef } from "react";
import { Button } from "react-aria-components";
import { controlStyle, OptionSelect } from "../OptionSelect";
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
          className={`${controlStyle} shrink-0`}
        >
          Try again
        </Button>
      </div>
    );
  }
  return (
    <div className="flex min-w-0 items-center gap-2">
      <OptionSelect
        label="Model"
        options={list.models}
        value={list.selected}
        onChange={(model) => void choose(model)}
        onOpenChange={(isOpen) => {
          if (isOpen) {
            reload();
          }
        }}
        placement="top start"
        triggerRef={trigger}
      />
      {failure !== null && <p role="alert">{failure}</p>}
    </div>
  );
}
