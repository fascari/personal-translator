import { useState } from "react";
import { detectLanguage } from "./detectLanguage";
import { otherLanguage } from "./options";
import type { Language, Operation, Tone } from "./options";

export type SourceChoice = Language | "detect";

/** What a profile sets until the user chooses something else. */
export interface ComposerDefaults {
  id: string;
  defaultOperation: Operation;
  defaultTone: Tone;
  targetLanguage: Language;
}

interface Choices {
  profileId: string | undefined;
  operation?: Operation;
  tone?: Tone;
  source?: SourceChoice;
  target?: Language;
}

export type Composer = ReturnType<typeof useComposer>;

/** Holds the choices of the next request. Another profile brings its own defaults back. */
export function useComposer(profile: ComposerDefaults | undefined) {
  const [saved, setChoices] = useState<Choices>({ profileId: profile?.id });
  const choices =
    saved.profileId === profile?.id ? saved : { profileId: profile?.id };
  const source: SourceChoice = choices.source ?? "detect";
  const target = choices.target ?? profile?.targetLanguage ?? "en-US";

  const change = (next: Omit<Choices, "profileId">) => {
    setChoices({ ...choices, ...next });
  };

  return {
    profileId: profile?.id,
    operation: choices.operation ?? profile?.defaultOperation ?? "translate",
    tone: choices.tone ?? profile?.defaultTone ?? "casual",
    source,
    target,
    chooseOperation: (operation: Operation) => {
      change({ operation });
    },
    chooseTone: (tone: Tone) => {
      change({ tone });
    },
    chooseSource: (next: SourceChoice) => {
      change({
        source: next,
        target: next === target ? otherLanguage(next) : target,
      });
    },
    chooseTarget: (next: Language) => {
      change({
        source: next === source ? otherLanguage(next) : source,
        target: next,
      });
    },
    /** Brings back the choices of an earlier request. */
    restore: (earlier: {
      operation: Operation;
      tone: Tone;
      sourceLanguage: Language | undefined;
      targetLanguage: Language;
      source: string;
    }) => {
      // Detects again when it can, or the next text would be sent in this language.
      const isDetected =
        detectLanguage(earlier.source) === earlier.sourceLanguage;
      change({
        operation: earlier.operation,
        tone: earlier.tone,
        source: isDetected ? "detect" : (earlier.sourceLanguage ?? "detect"),
        target: earlier.targetLanguage,
      });
    },
    swap: () => {
      change({ source: target, target: otherLanguage(target) });
    },
  };
}
