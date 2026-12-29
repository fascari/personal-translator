import { useEffect, useRef, useState } from "react";
import { Button } from "react-aria-components";
import type { Connection } from "../connections/api";
import { providerName } from "../connections/providerName";
import { errorMessage } from "../errorMessage";
import type { Model, ModelsApi } from "../models/api";
import { OptionSelect } from "../OptionSelect";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";
import type { Fallback } from "./api";

interface Props {
  models: ModelsApi;
  connections: readonly Connection[];
  listed: readonly Fallback[];
  isSaving: boolean;
  onAdd: (fallback: Fallback) => void;
  onCancel: () => void;
}

type Listing =
  | { kind: "loading" }
  | { kind: "loaded"; models: readonly Model[] }
  | { kind: "failed"; message: string };

export function AddFallback({
  models,
  connections,
  listed,
  isSaving,
  onAdd,
  onCancel,
}: Props) {
  const [provider, setProvider] = useState(connections[0]?.provider ?? "");
  const [chosen, setChosen] = useState<string | null>(null);
  const [listing, setListing] = useState<Listing>({ kind: "loading" });
  const group = useRef<HTMLDivElement>(null);

  useEffect(() => {
    // The pressed button left the screen and took the focus with it.
    group.current?.querySelector("button")?.focus();
  }, []);

  useEffect(() => {
    let active = true;
    models
      .list(provider)
      .then((answer) => {
        if (active) {
          setListing({ kind: "loaded", models: answer.models });
        }
      })
      .catch((error: unknown) => {
        if (active) {
          const message = errorMessage(error, "The models could not be read.");
          setListing({ kind: "failed", message });
        }
      });
    return () => {
      active = false;
    };
  }, [models, provider]);

  const free =
    listing.kind === "loaded"
      ? listing.models.filter(
          ({ id }) =>
            !listed.some(
              (fallback) =>
                fallback.provider === provider && fallback.model === id,
            ),
        )
      : [];
  const model = free.find(({ id }) => id === chosen) ?? free[0];

  return (
    <div
      ref={group}
      role="group"
      aria-label="New fallback"
      className="flex flex-col gap-3 rounded-lg border border-border p-3"
    >
      <div className="flex flex-wrap items-center gap-3">
        <OptionSelect
          label="Provider"
          showsLabel
          options={connections.map((connection) => ({
            id: connection.provider,
            name: providerName(connection.provider),
          }))}
          value={provider}
          onChange={(next) => {
            if (next !== provider) {
              setProvider(next);
              setListing({ kind: "loading" });
            }
          }}
        />
        {model && (
          <OptionSelect
            label="Model"
            showsLabel
            options={free}
            value={model.id}
            onChange={setChosen}
          />
        )}
      </div>
      <div role="status" className="text-sm text-content-muted empty:hidden">
        {listing.kind === "loading" && "Loading models…"}
        {listing.kind === "loaded" && !model && "No other model to add."}
        {listing.kind === "failed" && listing.message}
      </div>
      <div className="flex gap-2">
        <Button
          isDisabled={!model}
          isPending={isSaving}
          onPress={() => {
            if (model) {
              onAdd({ provider, model: model.id });
            }
          }}
          className={primaryButton}
        >
          Add
        </Button>
        <Button onPress={onCancel} className={secondaryButton}>
          Cancel
        </Button>
      </div>
    </div>
  );
}
