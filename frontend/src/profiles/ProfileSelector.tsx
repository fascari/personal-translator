import { useEffect, useRef } from "react";
import { Button } from "react-aria-components";
import { controlStyle, OptionSelect } from "../OptionSelect";
import type { ProfilesState } from "./useProfiles";

export function ProfileSelector({ state }: { state: ProfilesState }) {
  const { list, failure, reload, choose } = state;
  const trigger = useRef<HTMLButtonElement>(null);
  const hasRetried = useRef(false);
  const isListed = list !== null;
  useEffect(() => {
    // The pressed button left the screen and took the focus with it.
    if (isListed && hasRetried.current && document.activeElement === document.body) {
      trigger.current?.focus();
    }
  }, [isListed]);
  if (!list) {
    return failure === null ? null : (
      <div className="flex items-center gap-2 text-sm">
        <p role="alert">{failure}</p>
        <Button
          aria-label="Try again to read the profiles"
          onPress={() => {
            hasRetried.current = true;
            void reload();
          }}
          className={controlStyle}
        >
          Try again
        </Button>
      </div>
    );
  }
  return (
    <>
      <OptionSelect
        label="Voice"
        showsLabel
        options={list.profiles}
        value={list.selected}
        onChange={(id) => void choose(id)}
        triggerRef={trigger}
      />
      {failure !== null && (
        <p role="alert" className="text-sm">
          {failure}
        </p>
      )}
    </>
  );
}
