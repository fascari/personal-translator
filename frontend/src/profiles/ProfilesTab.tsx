import { useEffect, useRef } from "react";
import { Button, ListBox, ListBoxItem, Text } from "react-aria-components";
import { ConfirmDelete } from "../ConfirmDelete";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";
import { ProfileEditor } from "./ProfileEditor";
import type { ProfileEditing } from "./useProfileEditing";

export function ProfilesTab({ editing }: { editing: ProfileEditing }) {
  const { profiles, profile, hasDraft, failure } = editing;
  const newButton = useRef<HTMLButtonElement>(null);
  const exportButton = useRef<HTMLButtonElement>(null);
  const saveButton = useRef<HTMLButtonElement>(null);
  const hasPressedSave = useRef(false);
  useEffect(() => {
    const focused = document.activeElement;
    // Save is disabled once there is nothing to save, and would keep or drop the focus.
    if (
      !hasDraft &&
      hasPressedSave.current &&
      (focused === document.body || focused === saveButton.current)
    ) {
      exportButton.current?.focus();
    }
    hasPressedSave.current = false;
  }, [hasDraft]);
  const hasRetried = useRef(false);
  const isListed = profile !== undefined;
  useEffect(() => {
    // The pressed button left the screen and took the focus with it.
    if (isListed && hasRetried.current && document.activeElement === document.body) {
      newButton.current?.focus();
    }
  }, [isListed]);
  if (!profile) {
    return failure === null ? null : (
      <div className="flex flex-col items-start gap-2 text-sm">
        <p role="alert">{failure}</p>
        <Button
          onPress={() => {
            hasRetried.current = true;
            void editing.reload();
          }}
          className={secondaryButton}
        >
          Try again
        </Button>
      </div>
    );
  }
  return (
    <div className="flex min-h-0 flex-1 gap-4">
      <div className="flex w-52 shrink-0 flex-col gap-2">
        <ListBox
          aria-label="Profiles"
          items={profiles}
          selectionMode="single"
          disallowEmptySelection
          selectedKeys={[profile.id]}
          onSelectionChange={(keys) => {
            const chosen = profiles.find(
              ({ id }) => keys !== "all" && keys.has(id),
            );
            if (chosen) {
              editing.open(chosen.id);
            }
          }}
          className="min-h-0 flex-1 overflow-y-auto rounded-md border border-border p-1 outline-none"
        >
          {({ name, isBuiltIn }) => (
            <ListBoxItem
              textValue={name}
              className="flex cursor-default flex-col rounded-md px-2 py-1.5 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[selected]:bg-surface-muted data-[selected]:font-medium"
            >
              <Text slot="label" className="truncate">
                {name}
              </Text>
              {isBuiltIn && (
                <Text
                  slot="description"
                  className="text-xs font-normal text-content-muted"
                >
                  Built-in, read-only
                </Text>
              )}
            </ListBoxItem>
          )}
        </ListBox>
        <div className="flex flex-wrap gap-2">
          <Button
            ref={newButton}
            onPress={() => void editing.create()}
            className={secondaryButton}
          >
            New
          </Button>
          <Button
            onPress={() => void editing.importFile()}
            className={secondaryButton}
          >
            Import…
          </Button>
          <Button
            isDisabled={hasDraft}
            onPress={() => void editing.duplicate(profile.id)}
            className={secondaryButton}
          >
            Duplicate
          </Button>
        </div>
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-3">
        <ProfileEditor
          key={profile.id}
          profile={profile}
          onChange={editing.edit}
        />
        {failure !== null && (
          <p role="alert" className="text-sm">
            {failure}
          </p>
        )}
        <div className="flex items-center gap-2">
          {!profile.isBuiltIn && (
            <ConfirmDelete
              label="Delete…"
              title={`Delete “${profile.name}”?`}
              description="You can't undo this. Export the profile first if you want to keep a copy."
              onDelete={() => {
                void editing.remove(profile.id).then(() => {
                  newButton.current?.focus();
                });
              }}
            />
          )}
          <Button
            ref={exportButton}
            isDisabled={hasDraft}
            onPress={() => void editing.exportFile(profile.id)}
            className={secondaryButton}
          >
            Export…
          </Button>
          <span
            role="status"
            className="ml-auto text-sm text-content-muted"
          >
            {hasDraft ? "Not saved yet" : ""}
          </span>
          {!profile.isBuiltIn && (
            <Button
              isDisabled={!hasDraft}
              ref={saveButton}
              onPress={() => {
                hasPressedSave.current = true;
                void editing.save(profile);
              }}
              className={primaryButton}
            >
              Save
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
