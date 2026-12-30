import { useEffect, useRef, useState } from "react";
import { Button, Label, TextArea, TextField } from "react-aria-components";
import type { ConnectionsApi } from "../connections/api";
import { failureCard } from "../connections/failureCard";
import { useConnections } from "../connections/useConnections";
import type { ProfilesApi } from "../profiles/api";
import { useProfiles } from "../profiles/useProfiles";
import type { Draft, TranslationApi } from "../translation/api";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";
import { detectLanguage } from "../translation/detectLanguage";
import { isComposing } from "../translation/isComposing";
import { OperationSelector } from "../translation/OperationSelector";
import {
  languages,
  nameOf,
  operations,
  otherLanguage,
} from "../translation/options";
import type { Language, Operation } from "../translation/options";
import { useComposer } from "../translation/useComposer";
import { useTranslation } from "../translation/useTranslation";
import type { PanelApi, PanelContent } from "./api";
import { PanelResult } from "./PanelResult";
import { usePanelHeight } from "./usePanelHeight";

interface Props {
  api: PanelApi;
  connections: ConnectionsApi;
  profiles: ProfilesApi;
  translation: TranslationApi;
}

export function QuickPanel({
  api,
  connections,
  profiles,
  translation,
}: Props) {
  const providers = useConnections(connections);
  const { active, listing } = providers;
  const isProviderMissing = listing === "loaded" && !active;
  const { list, failure: profilesFailure } = useProfiles(profiles);
  const composer = useComposer(
    list?.profiles.find(({ id }) => id === list.selected),
  );
  const { operation, tone, profileId } = composer;
  const [text, setText] = useState("");
  const [isAskingLanguage, setIsAskingLanguage] = useState(false);
  const { state, copyState, translate, cancel, clear, copy } = useTranslation(
    translation,
    {
      onFailure: providers.refreshListing,
      session: isProviderMissing
        ? null
        : active && `${active.provider} ${String(providers.signIns)}`,
    },
  );
  const isRunning = state.kind === "streaming";
  const hasText = text.trim() !== "";
  const canRun = hasText && profileId !== undefined && !isProviderMissing;
  const textArea = useRef<HTMLTextAreaElement>(null);
  const content = usePanelHeight(api);

  const languagesFor = (
    requested: Operation,
    source: Language | undefined,
  ) => ({
    sourceLanguage: source,
    targetLanguage:
      requested === "translate" && source
        ? otherLanguage(source)
        : composer.target,
  });

  const send = (source: Language | undefined) => {
    setIsAskingLanguage(false);
    if (profileId !== undefined) {
      void translate({
        operation,
        tone,
        ...languagesFor(operation, source),
        profileId,
        text,
      });
    }
  };

  const run = () => {
    if (!canRun || isRunning) {
      return;
    }
    const detected = detectLanguage(text);
    if (operation === "translate" && !detected) {
      setIsAskingLanguage(true);
      return;
    }
    send(detected);
  };

  const nextDraft = (): Draft => ({
    operation,
    tone,
    ...languagesFor(operation, detectLanguage(text)),
    source: text,
  });

  const shownContent = (): PanelContent | null => {
    if (state.kind === "done") {
      const { translation: result } = state;
      const { operation: requested, text: sent, ...rest } = state.request;
      const choices = {
        sourceLanguage: rest.sourceLanguage,
        targetLanguage: rest.targetLanguage,
      };
      const isEdited = text !== sent;
      return {
        // An edited text is the start of the next request, so the choices of the last one don't fit it.
        draft: isEdited
          ? nextDraft()
          : { operation: requested, tone, ...choices, source: text },
        result: {
          request: { operation: requested, text: sent, ...choices },
          translation: result,
        },
      };
    }
    return hasText ? { draft: nextDraft() } : null;
  };
  const openInMain = () => void api.openInMain(shownContent());

  useEffect(() => {
    const focusText = () => textArea.current?.focus();
    focusText();
    window.addEventListener("focus", focusText);
    return () => {
      window.removeEventListener("focus", focusText);
    };
  }, []);

  useEffect(() => {
    const actionFor = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        return isRunning ? cancel : () => void api.hide();
      }
      if (event.metaKey && event.key === "w") {
        return () => void api.hide();
      }
      if (
        event.metaKey &&
        event.shiftKey &&
        event.key.toLowerCase() === "c" &&
        state.kind === "done"
      ) {
        return () => void copy();
      }
      const isInText = event.target === textArea.current;
      if (event.key === "Enter" && !event.shiftKey && isInText) {
        return run;
      }
      return null;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (isComposing(event)) {
        return;
      }
      const act = actionFor(event);
      if (!act) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) {
        act();
      }
    };
    // On the way down, because the text box stops the keys it handles.
    window.addEventListener("keydown", onKeyDown, true);
    return () => {
      window.removeEventListener("keydown", onKeyDown, true);
    };
  });

  return (
    <main className="h-screen overflow-y-auto">
      <h1 className="sr-only">Quick panel</h1>
      <div ref={content} className="flex flex-col gap-3 p-4">
        <div className="flex justify-center">
          <OperationSelector
            value={operation}
            onChange={(next) => {
              setIsAskingLanguage(false);
              composer.chooseOperation(next);
              // Otherwise Enter would press the operation again and not run it.
              textArea.current?.focus();
            }}
          />
        </div>
        <TextField
          value={text}
          onChange={(next) => {
            setIsAskingLanguage(false);
            setText(next);
          }}
          className="flex flex-col"
        >
          <Label className="sr-only">Source text</Label>
          <TextArea
            ref={textArea}
            rows={3}
            placeholder="Type or paste text"
            className="resize-none rounded-md border border-border bg-surface-muted p-3 outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent"
          />
        </TextField>
        {isProviderMissing && (
          <p role="alert" className="text-sm">
            No provider is connected. Open the main window to choose what
            translates your text.
          </p>
        )}
        {profilesFailure !== null && (
          <p role="alert" className="text-sm">
            {profilesFailure}
          </p>
        )}
        {isAskingLanguage && (
          <LanguageQuestion
            onAnswer={(language) => {
              send(language);
              textArea.current?.focus();
            }}
          />
        )}
        <div className="flex items-center gap-2">
          <Button
            onPress={openInMain}
            isDisabled={isRunning}
            className={isProviderMissing ? primaryButton : secondaryButton}
          >
            Open in main window
          </Button>
          <Button
            onPress={() => {
              setText("");
              setIsAskingLanguage(false);
              clear();
              textArea.current?.focus();
            }}
            isDisabled={isRunning || (text === "" && state.kind === "empty")}
            className={`${secondaryButton} ml-auto`}
          >
            Clear
          </Button>
          {/* The key keeps a press that began on Cancel from ending on Translate,
              because that would send the text again. */}
          <Button
            key={isRunning ? "cancel" : "run"}
            onPress={() => {
              if (isRunning) {
                cancel();
              } else {
                run();
              }
              textArea.current?.focus();
            }}
            isDisabled={!isRunning && !canRun}
            className={
              isRunning || state.kind === "done"
                ? secondaryButton
                : primaryButton
            }
          >
            {isRunning ? "Cancel" : nameOf(operations, operation)}
            <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
              {isRunning ? "esc" : "↩"}
            </kbd>
          </Button>
        </div>
        {state.kind !== "empty" && (
          <PanelResult
            state={state}
            copyState={copyState}
            onCopy={() => void copy()}
            renderFailure={(failure) => failureCard(failure, providers)}
          />
        )}
      </div>
    </main>
  );
}

function LanguageQuestion({
  onAnswer,
}: {
  onAnswer: (language: Language) => void;
}) {
  const question = "Which language is your text in?";
  const group = useRef<HTMLDivElement>(null);
  useEffect(() => {
    group.current?.querySelector("button")?.focus();
  }, []);
  return (
    <div
      ref={group}
      role="group"
      aria-label={question}
      className="flex items-center gap-2 text-sm"
    >
      <p role="status">{question}</p>
      {languages.map(({ id, name }) => (
        <Button
          key={id}
          onPress={() => {
            onAnswer(id);
          }}
          className={secondaryButton}
        >
          {name}
        </Button>
      ))}
    </div>
  );
}
