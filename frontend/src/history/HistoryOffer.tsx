import { useState } from "react";
import { Button } from "react-aria-components";
import { errorMessage } from "../errorMessage";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";

interface Props {
  onAnswer: (isOn: boolean) => Promise<void>;
}

/** Asks once whether to save results, because nothing is saved until the user says so. */
export function HistoryOffer({ onAnswer }: Props) {
  const [failure, setFailure] = useState<string | null>(null);
  const answer = async (isOn: boolean) => {
    try {
      await onAnswer(isOn);
    } catch (error) {
      setFailure(errorMessage(error, "This choice could not be saved."));
    }
  };
  return (
    <section
      aria-label="Save history"
      className="mx-4 mb-3 flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface-muted p-3 text-sm"
    >
      <p className="min-w-60 flex-1">
        Save your results to find them later? They stay on this Mac. You can
        change this in Settings.
      </p>
      <Button onPress={() => void answer(false)} className={secondaryButton}>
        Not now
      </Button>
      <Button onPress={() => void answer(true)} className={primaryButton}>
        Save history
      </Button>
      {failure !== null && (
        <p role="alert" className="w-full">
          {failure}
        </p>
      )}
    </section>
  );
}
