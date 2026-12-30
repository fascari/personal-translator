import { useCallback, useEffect, useRef, useState } from "react";
import { ToggleButton } from "react-aria-components";
import type { ConnectionsApi } from "./connections/api";
import { ChatGPTPlanBar } from "./connections/ChatGPTPlanBar";
import { ConnectionsMenu } from "./connections/ConnectionsMenu";
import { failureCard } from "./connections/failureCard";
import { ProviderChoice } from "./connections/ProviderChoice";
import { useConnections } from "./connections/useConnections";
import type { HistoryApi, HistoryEntry } from "./history/api";
import { AddExample } from "./history/AddExample";
import { HistoryOffer } from "./history/HistoryOffer";
import { HistorySidebar } from "./history/HistorySidebar";
import { ResultRating } from "./history/ResultRating";
import { useRatings } from "./history/useRatings";
import type { ModelsApi } from "./models/api";
import { ModelSelector } from "./models/ModelSelector";
import { OptionSelect } from "./OptionSelect";
import type { PanelApi } from "./panel/api";
import type { ProfilesApi } from "./profiles/api";
import { ProfileSelector } from "./profiles/ProfileSelector";
import { useProfiles } from "./profiles/useProfiles";
import type { SettingsApi } from "./settings/api";
import { useSettings } from "./settings/useSettings";
import type {
  ShownResult,
  Translation,
  TranslationApi,
} from "./translation/api";
import { OperationSelector } from "./translation/OperationSelector";
import { tones } from "./translation/options";
import { TranslationView } from "./translation/TranslationView";
import type { TranslationHandle } from "./translation/TranslationView";
import { useComposer } from "./translation/useComposer";
import type { UpdatesApi } from "./updates/api";
import { UpdateNotice } from "./updates/UpdateNotice";

// The width of the sidebar, w-70.
const sidebarWidth = 280;

interface AppProps {
  connections: ConnectionsApi;
  history: HistoryApi;
  models: ModelsApi;
  panel: Pick<PanelApi, "onContent">;
  profiles: ProfilesApi;
  settings: SettingsApi;
  translation: TranslationApi;
  updates: UpdatesApi;
}

export function App({
  connections,
  history,
  models,
  panel,
  profiles,
  settings,
  translation,
  updates,
}: AppProps) {
  const state = useConnections(connections);
  const { settings: saved, saveHistory } = useSettings(settings);
  const voices = useProfiles(profiles);
  const voice = voices.list?.profiles.find(
    ({ id }) => id === voices.list?.selected,
  );
  const composer = useComposer(voice);
  const { active, listing } = state;
  const isChoosing = listing === "loaded" && !active;
  const session = active && `${active.provider} ${String(state.signIns)}`;
  const translate = useRef<HTMLDivElement>(null);
  const editor = useRef<TranslationHandle>(null);
  const [showsHistory, setShowsHistory] = useState(false);
  const [completed, setCompleted] = useState(0);
  const ratings = useRatings(history);
  const { forget } = ratings;
  const finish = useCallback(
    ({ historyId }: Translation) => {
      setCompleted((current) => current + 1);
      if (historyId !== undefined) {
        forget(historyId);
      }
    },
    [forget],
  );
  useEffect(
    () =>
      panel.onContent(({ draft, result }) => {
        editor.current?.open(draft, result);
        // The history does not announce a result that the panel saved.
        setCompleted((current) => current + 1);
      }),
    [panel],
  );
  const renderActions = (result: ShownResult) => {
    const { historyId } = result.translation;
    if (historyId === undefined) {
      return null;
    }
    const rating = ratings.of(historyId);
    return (
      <ResultRating
        key={historyId}
        rating={rating}
        onRate={(next) => ratings.rate(historyId, next)}
      >
        {voice && rating === "liked" && (
          <AddExample
            key={voice.id}
            profile={voice}
            result={result}
            onAdd={(example, replace) =>
              voices.addExample(voice.id, example, replace)
            }
          />
        )}
      </ResultRating>
    );
  };
  const isHistoryShown = showsHistory && !isChoosing;
  const wasHistoryShown = useRef(false);
  const resizing = useRef(Promise.resolve());
  useEffect(() => {
    if (wasHistoryShown.current === isHistoryShown) {
      return;
    }
    wasHistoryShown.current = isHistoryShown;
    // One at a time, because two calls to Go can arrive in the other order.
    resizing.current = resizing.current
      .then(() => history.setSidebarWidth(isHistoryShown ? sidebarWidth : 0))
      // The history still fits in a window that could not grow.
      .catch(() => undefined);
  }, [history, isHistoryShown]);
  const focusSource = () => {
    translate.current?.querySelector("textarea")?.focus();
  };
  const wasChoosing = useRef(isChoosing);
  useEffect(() => {
    const hasChosen = wasChoosing.current && !isChoosing;
    wasChoosing.current = isChoosing;
    // The pressed button left with the choice screen and took the focus with it.
    if (hasChosen && document.activeElement === document.body) {
      focusSource();
    }
  }, [isChoosing]);
  const showsPlan =
    active?.provider === "chatgpt" || (listing === "failed" && !active);
  const modelSelector = active && (
    <ModelSelector
      key={`${session ?? ""} ${active.label}`}
      api={models}
      provider={active.provider}
      status={active.status}
      onFailure={state.refreshListing}
    />
  );
  return (
    <main className="flex h-screen">
      {isHistoryShown && (
        <HistorySidebar
          api={history}
          revision={completed}
          isSaving={saved?.history === "on"}
          onOpen={(entry) => {
            ratings.learn(entry.id, entry.rating);
            editor.current?.open(entry, savedResult(entry));
          }}
        />
      )}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="grid grid-cols-[1fr_auto_1fr] items-center px-4 py-2">
          <h1 className="sr-only">Personal Translator</h1>
          {!isChoosing && (
            <ToggleButton
              isSelected={showsHistory}
              onChange={setShowsHistory}
              className="cursor-default justify-self-start rounded-md px-3 py-1 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:bg-surface-muted data-[selected]:bg-surface-muted data-[selected]:font-semibold"
            >
              History
            </ToggleButton>
          )}
          <div className="col-start-2">
            {!isChoosing && (
              <OperationSelector
                value={composer.operation}
                onChange={composer.chooseOperation}
              />
            )}
          </div>
          <div className="col-start-3 justify-self-end">
            <ConnectionsMenu
              state={state}
              userName={saved?.displayName ?? ""}
              onOpenSettings={() => void settings.open()}
            />
          </div>
        </header>
        <UpdateNotice api={updates} />
        {isChoosing && <ProviderChoice state={state} />}
        {/* Hidden and not removed, so the text survives a change of provider. */}
        <div
          ref={translate}
          hidden={isChoosing}
          className="flex min-h-0 flex-1 flex-col"
        >
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 pb-2">
            <ProfileSelector state={voices} />
            {composer.operation !== "explain" && (
              <OptionSelect
                label="Tone"
                showsLabel
                options={tones}
                value={composer.tone}
                onChange={composer.chooseTone}
              />
            )}
          </div>
          {active && saved?.history === "not_asked" && (
            <HistoryOffer
              onAnswer={async (isOn) => {
                await saveHistory(isOn);
                focusSource();
              }}
            />
          )}
          <TranslationView
            ref={editor}
            api={translation}
            composer={composer}
            session={
              isChoosing
                ? null
                : session && `${session} ${composer.profileId ?? ""}`
            }
            onDone={finish}
            onFailure={state.refreshListing}
            renderFailure={(failure) => failureCard(failure, state)}
            renderActions={renderActions}
          />
        </div>
        {showsPlan && (
          <ChatGPTPlanBar state={state} modelSelector={modelSelector} />
        )}
        {active && !showsPlan && (
          <footer
            aria-label="Model"
            className="flex min-h-13 items-center border-t border-border px-4 py-2 text-sm"
          >
            {modelSelector}
          </footer>
        )}
      </div>
    </main>
  );
}

function savedResult(entry: HistoryEntry): ShownResult {
  const { id, operation, sourceLanguage, targetLanguage } = entry;
  const { source, result, provider, model } = entry;
  return {
    request: { operation, text: source, sourceLanguage, targetLanguage },
    translation: { text: result, provider, model, historyId: id },
  };
}
