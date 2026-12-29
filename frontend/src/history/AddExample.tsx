import { useEffect, useRef, useState } from "react";
import {
  Button,
  Header,
  Menu,
  MenuItem,
  MenuSection,
  MenuTrigger,
  Popover,
  Text,
} from "react-aria-components";
import { errorMessage } from "../errorMessage";
import { maxExamples } from "../profiles/api";
import type { Example, Profile } from "../profiles/api";
import type { ShownResult } from "../translation/api";
import { secondaryButton } from "../translation/buttonStyles";

interface Props {
  profile: Profile;
  result: ShownResult;
  /** Takes the position to replace, or null while there is room. */
  onAdd: (example: Example, replace: number | null) => Promise<void>;
}

/** Shows nothing when the result cannot teach this profile, such as one in the other direction. */
export function AddExample({ profile, result, onAdd }: Props) {
  const { request, translation } = result;
  const example = { source: request.text, result: translation.text };
  const isAdded = profile.examples.some(
    ({ source, result: known }) =>
      source === example.source && known === example.result,
  );
  const [failure, setFailure] = useState<string | null>(null);
  const [isAdding, setIsAdding] = useState(false);
  const status = useRef<HTMLParagraphElement>(null);
  const hasPressed = useRef(false);
  useEffect(() => {
    // The pressed button left the screen and took the focus with it.
    if (
      isAdded &&
      hasPressed.current &&
      document.activeElement === document.body
    ) {
      status.current?.focus();
    }
  }, [isAdded]);

  const canTeach =
    !profile.isBuiltIn &&
    request.operation === "translate" &&
    request.sourceLanguage === profile.sourceLanguage &&
    request.targetLanguage === profile.targetLanguage;
  if (!canTeach) {
    return null;
  }

  const add = async (replace: number | null) => {
    hasPressed.current = true;
    setIsAdding(true);
    setFailure(null);
    try {
      await onAdd(example, replace);
    } catch (error) {
      setFailure(
        errorMessage(error, "The example could not be added. Try again."),
      );
    }
    setIsAdding(false);
  };
  const isFull = profile.examples.length >= maxExamples;
  return (
    <>
      {!isAdded && !isFull && (
        <Button
          isPending={isAdding}
          onPress={() => void add(null)}
          className={secondaryButton}
        >
          Add to examples
        </Button>
      )}
      {!isAdded && isFull && (
        <MenuTrigger>
          <Button isPending={isAdding} className={secondaryButton}>
            Add to examples…
          </Button>
          <Popover className="max-h-72 w-80 overflow-y-auto rounded-lg border border-border bg-surface p-1 shadow-lg">
            <Menu
              onAction={(position) => void add(Number(position))}
              className="outline-none"
            >
              <MenuSection>
                <Header className="px-2 py-1 text-xs text-content-muted">
                  {profile.name} already has {maxExamples} examples. Choose the
                  one to replace.
                </Header>
                {profile.examples.map(({ source, result: known }, position) => (
                  <MenuItem
                    key={position}
                    id={position}
                    textValue={source}
                    className="flex cursor-default flex-col rounded-md px-2 py-1 text-sm outline-none data-[focused]:bg-accent data-[focused]:text-on-accent"
                  >
                    <Text slot="label" className="truncate">
                      {source}
                    </Text>
                    <Text slot="description" className="truncate text-xs">
                      {known}
                    </Text>
                  </MenuItem>
                ))}
              </MenuSection>
            </Menu>
          </Popover>
        </MenuTrigger>
      )}
      <p
        ref={status}
        role="status"
        tabIndex={-1}
        className="text-sm text-content-muted outline-none empty:hidden"
      >
        {isAdded && `In the examples of ${profile.name}`}
      </p>
      {failure !== null && (
        <p role="alert" className="basis-full text-sm">
          {failure}
        </p>
      )}
    </>
  );
}
