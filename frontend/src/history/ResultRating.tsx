import { useRef, useState } from "react";
import type { ReactNode } from "react";
import { ToggleButton } from "react-aria-components";
import { errorMessage } from "../errorMessage";
import { nameOf } from "../translation/options";
import { ratingOptions } from "./api";
import type { Rating } from "./api";

const choices = [
  { rating: "liked", icon: "👍" },
  { rating: "disliked", icon: "👎" },
] as const;

interface Props {
  rating: Rating;
  onRate: (rating: Rating) => Promise<void>;
  /** What else can be done with this result. */
  children?: ReactNode;
}

export function ResultRating({ rating, onRate, children }: Props) {
  const [failure, setFailure] = useState<string | null>(null);
  const isSaving = useRef(false);
  const rate = async (next: Rating) => {
    // Two at once could be saved in the other order.
    if (isSaving.current) {
      return;
    }
    isSaving.current = true;
    try {
      await onRate(next);
      setFailure(null);
    } catch (error) {
      setFailure(
        errorMessage(error, "The rating could not be saved. Try again."),
      );
    } finally {
      isSaving.current = false;
    }
  };
  return (
    <>
      <div role="group" aria-label="Rating" className="flex gap-1">
        {choices.map(({ rating: choice, icon }) => (
          <ToggleButton
            key={choice}
            aria-label={nameOf(ratingOptions, choice)}
            isSelected={rating === choice}
            onChange={(isSelected) => void rate(isSelected ? choice : "")}
            className="cursor-default rounded-md border border-transparent px-2 py-1.5 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:bg-surface-muted data-[selected]:border-border data-[selected]:bg-surface-muted"
          >
            <span aria-hidden="true">{icon}</span>
          </ToggleButton>
        ))}
      </div>
      {children}
      {failure !== null && (
        <p role="alert" className="basis-full text-sm">
          {failure}
        </p>
      )}
    </>
  );
}
