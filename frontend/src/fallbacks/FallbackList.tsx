import { useEffect, useRef, useState } from "react";
import { Button } from "react-aria-components";
import type { Connection } from "../connections/api";
import { providerName } from "../connections/providerName";
import type { ModelsApi } from "../models/api";
import { controlStyle } from "../OptionSelect";
import { AddFallback } from "./AddFallback";
import type { Fallback, FallbacksApi } from "./api";
import { useFallbacks } from "./useFallbacks";

interface Props {
  api: FallbacksApi;
  models: ModelsApi;
  connections: readonly Connection[];
}

function nameOf({ provider, model }: Fallback): string {
  return `${providerName(provider)}, ${model}`;
}

export function FallbackList({ api, models, connections }: Props) {
  const { list, failure, isSaving, reload, save } = useFallbacks(api);
  const [isAdding, setIsAdding] = useState(false);
  const [moved, setMoved] = useState("");
  const add = useRef<HTMLButtonElement>(null);
  const rows = useRef<HTMLOListElement>(null);
  const focusNext = useRef<string | null>(null);

  useEffect(() => {
    const target =
      focusNext.current === "add"
        ? add.current
        : rows.current?.querySelector<HTMLButtonElement>(
            `[data-move="${focusNext.current ?? ""}"]`,
          );
    if (target) {
      focusNext.current = null;
      target.focus();
    }
  }, [list, isAdding]);

  if (list === null) {
    return failure === null ? null : (
      <div className="flex flex-col items-start gap-2 text-sm">
        <p role="alert">{failure}</p>
        <Button onPress={reload} className={controlStyle}>
          Try again
        </Button>
      </div>
    );
  }

  const saveAndFocus = async (next: readonly Fallback[], target: string) => {
    focusNext.current = target;
    const isSaved = await save(next);
    if (!isSaved) {
      focusNext.current = null;
    }
    return isSaved;
  };
  const move = async (name: string, from: number, to: number) => {
    const next = [...list];
    next.splice(to, 0, ...next.splice(from, 1));
    // At an end the pressed button is disabled and would lose the focus.
    const directionAtEnd = to === 0 ? "down" : "up";
    const isAtEnd = to === 0 || to === list.length - 1;
    const direction = to < from ? "up" : "down";
    const target = `${String(to)}-${isAtEnd ? directionAtEnd : direction}`;
    if (await saveAndFocus(next, target)) {
      setMoved(`${name} is now ${String(to + 1)} of ${String(next.length)}`);
    }
  };

  return (
    <section
      aria-labelledby="fallbacks"
      className="flex flex-col items-start gap-2 text-sm"
    >
      <h2 id="fallbacks" className="font-medium">
        If it can't answer, try
      </h2>
      <p className="text-xs text-content-muted">
        The app tries these in order, once each, and shows which one answered.
        Your text goes to each one it tries. A profile that uses only models on
        this Mac skips the others.
      </p>
      {list.length > 0 && (
        <ol ref={rows} className="flex w-full flex-col gap-1">
          {list.map((fallback, index) => {
            const name = nameOf(fallback);
            const isConnected = connections.some(
              ({ provider, status }) =>
                provider === fallback.provider && status !== "needs_sign_in",
            );
            return (
              <li
                key={`${fallback.provider} ${fallback.model}`}
                className="flex items-center gap-2 rounded-md bg-surface-muted px-3 py-1.5"
              >
                <span className="min-w-0 flex-1 truncate">
                  {name}
                  {!isConnected && (
                    <span className="text-content-muted">
                      {" "}
                      (not connected, skipped)
                    </span>
                  )}
                </span>
                <Button
                  data-move={`${String(index)}-up`}
                  aria-label={`Move ${name} up`}
                  isDisabled={index === 0}
                  isPending={isSaving}
                  onPress={() => void move(name, index, index - 1)}
                  className={controlStyle}
                >
                  <span aria-hidden="true">↑</span>
                </Button>
                <Button
                  data-move={`${String(index)}-down`}
                  aria-label={`Move ${name} down`}
                  isDisabled={index === list.length - 1}
                  isPending={isSaving}
                  onPress={() => void move(name, index, index + 1)}
                  className={controlStyle}
                >
                  <span aria-hidden="true">↓</span>
                </Button>
                <Button
                  aria-label={`Remove ${name}`}
                  isPending={isSaving}
                  onPress={() => {
                    void saveAndFocus(
                      list.filter((_, i) => i !== index),
                      "add",
                    );
                  }}
                  className={controlStyle}
                >
                  <span aria-hidden="true">✕</span>
                </Button>
              </li>
            );
          })}
        </ol>
      )}
      <span role="status" className="sr-only">
        {moved}
      </span>
      {isAdding ? (
        <AddFallback
          models={models}
          connections={connections}
          listed={list}
          isSaving={isSaving}
          onAdd={(fallback) => {
            void saveAndFocus([...list, fallback], "add").then((isSaved) => {
              setIsAdding(!isSaved);
            });
          }}
          onCancel={() => {
            focusNext.current = "add";
            setIsAdding(false);
          }}
        />
      ) : (
        <Button
          ref={add}
          isDisabled={connections.length === 0}
          onPress={() => {
            setIsAdding(true);
          }}
          className={controlStyle}
        >
          Add a fallback…
        </Button>
      )}
      {failure !== null && <p role="alert">{failure}</p>}
    </section>
  );
}
