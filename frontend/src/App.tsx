import { useEffect, useRef } from "react";
import type { ConnectionsApi } from "./connections/api";
import { ChatGPTFailureCard } from "./connections/ChatGPTFailureCard";
import { ChatGPTPlanBar } from "./connections/ChatGPTPlanBar";
import { ConnectionsMenu } from "./connections/ConnectionsMenu";
import { OllamaFailureCard } from "./connections/OllamaFailureCard";
import { ProviderChoice } from "./connections/ProviderChoice";
import { useConnections } from "./connections/useConnections";
import type { ConnectionsState } from "./connections/useConnections";
import type { ModelsApi } from "./models/api";
import { ModelSelector } from "./models/ModelSelector";
import { OptionSelect } from "./OptionSelect";
import type { ProfilesApi } from "./profiles/api";
import { ProfileSelector } from "./profiles/ProfileSelector";
import { useProfiles } from "./profiles/useProfiles";
import type { SettingsApi } from "./settings/api";
import { useSettings } from "./settings/useSettings";
import type { Failure, TranslationApi } from "./translation/api";
import { OperationSelector } from "./translation/OperationSelector";
import { tones } from "./translation/options";
import { TranslationView } from "./translation/TranslationView";
import { useComposer } from "./translation/useComposer";

interface AppProps {
  connections: ConnectionsApi;
  models: ModelsApi;
  profiles: ProfilesApi;
  settings: SettingsApi;
  translation: TranslationApi;
}

export function App({
  connections,
  models,
  profiles,
  settings,
  translation,
}: AppProps) {
  const state = useConnections(connections);
  const { settings: saved } = useSettings(settings);
  const voices = useProfiles(profiles);
  const composer = useComposer(
    voices.list?.profiles.find(({ id }) => id === voices.list?.selected),
  );
  const { active, listing } = state;
  const isChoosing = listing === "loaded" && !active;
  const session = active && `${active.provider} ${String(state.signIns)}`;
  const translate = useRef<HTMLDivElement>(null);
  const wasChoosing = useRef(isChoosing);
  useEffect(() => {
    const hasChosen = wasChoosing.current && !isChoosing;
    wasChoosing.current = isChoosing;
    // The pressed button left with the choice screen and took the focus with it.
    if (hasChosen && document.activeElement === document.body) {
      translate.current?.querySelector("textarea")?.focus();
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
    <main className="flex h-screen flex-col">
      <header className="grid grid-cols-[1fr_auto_1fr] items-center px-4 py-2">
        <h1 className="sr-only">Personal Translator</h1>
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
        <TranslationView
          api={translation}
          composer={composer}
          session={
            isChoosing
              ? null
              : session && `${session} ${composer.profileId ?? ""}`
          }
          onFailure={state.refreshListing}
          renderFailure={(failure) => failureCard(failure, state)}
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
    </main>
  );
}

function failureCard({ kind }: Failure, state: ConnectionsState) {
  switch (kind) {
    case "other":
    case "local_only":
      return null;
    case "not_running":
    case "no_model":
      return (
        <OllamaFailureCard failure={kind} address={state.ollama?.label} />
      );
    default:
      return (
        <ChatGPTFailureCard
          failure={kind}
          hasAccount={state.chatgpt !== undefined}
          onManageUsage={() => void state.manageUsage()}
        />
      );
  }
}
