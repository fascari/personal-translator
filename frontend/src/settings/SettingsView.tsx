import {
  Button,
  Label,
  RadioButton,
  RadioField,
  RadioGroup,
  Tab,
  TabList,
  TabPanel,
  Tabs,
} from "react-aria-components";
import type { ConnectionsApi } from "../connections/api";
import { providerName } from "../connections/providerName";
import { useConnections } from "../connections/useConnections";
import type { ConnectionsState } from "../connections/useConnections";
import type { FallbacksApi } from "../fallbacks/api";
import { FallbackList } from "../fallbacks/FallbackList";
import type { HistoryApi } from "../history/api";
import { HistorySettings } from "../history/HistorySettings";
import type { ModelsApi } from "../models/api";
import type { ProfilesApi } from "../profiles/api";
import { ProfilesTab } from "../profiles/ProfilesTab";
import { useProfileEditing } from "../profiles/useProfileEditing";
import { secondaryButton } from "../translation/buttonStyles";
import { UpdateSettings } from "../updates/UpdateSettings";
import type { Settings, SettingsApi } from "./api";
import { LoginSettings } from "./LoginSettings";
import { SavedField } from "./SavedField";
import { useSettings } from "./useSettings";

interface Props {
  api: SettingsApi;
  connections: ConnectionsApi;
  fallbacks: FallbacksApi;
  history: HistoryApi;
  models: ModelsApi;
  profiles: ProfilesApi;
}

const tab =
  "cursor-default rounded-md px-3 py-1 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[selected]:bg-surface-muted data-[selected]:font-medium";

export function SettingsView({
  api,
  connections,
  fallbacks,
  history,
  models,
  profiles,
}: Props) {
  const saved = useSettings(api);
  const { settings, hasFailed, reload } = saved;
  const state = useConnections(connections);
  const editing = useProfileEditing(profiles);

  if (!settings) {
    return hasFailed ? (
      <main className="flex flex-col items-start gap-2 p-4 text-sm">
        <p role="alert">The settings could not be read.</p>
        <Button
          onPress={reload}
          className={secondaryButton}
        >
          Try again
        </Button>
      </main>
    ) : null;
  }
  return (
    <main className="flex h-screen flex-col p-4">
      <h1 className="sr-only">Settings</h1>
      <Tabs className="flex min-h-0 flex-1 flex-col gap-4">
        <TabList
          aria-label="Settings"
          className="flex justify-center gap-1 border-b border-border pb-2"
        >
          <Tab id="general" className={tab}>
            General
          </Tab>
          <Tab id="connections" className={tab}>
            Connections
          </Tab>
          <Tab id="profiles" className={tab}>
            Profiles
          </Tab>
        </TabList>
        <TabPanel
          id="general"
          className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-1 outline-none"
        >
          <SavedField
            label="Your name"
            value={settings.displayName}
            onSave={saved.saveDisplayName}
          />
          <LoginSettings api={api} />
          <HistorySettings
            api={history}
            settings={settings}
            saveHistory={saved.saveHistory}
            saveRetention={saved.saveHistoryRetention}
          />
          <UpdateSettings
            isOn={settings.checksForUpdates}
            onSave={saved.saveUpdateChecks}
          />
        </TabPanel>
        <TabPanel
          id="connections"
          className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-1 outline-none"
        >
          <ActiveProvider state={state} />
          <FallbackList
            api={fallbacks}
            models={models}
            connections={state.connections}
          />
          <SavedField
            label="Ollama address"
            value={settings.ollamaAddress}
            description={addressNote(settings)}
            onSave={saved.saveOllamaAddress}
          />
        </TabPanel>
        <TabPanel
          id="profiles"
          className="flex min-h-0 flex-1 outline-none"
        >
          <ProfilesTab editing={editing} />
        </TabPanel>
      </Tabs>
    </main>
  );
}

function addressNote({
  ollamaAddress,
  ollamaIsLocal,
}: Settings): string | undefined {
  if (ollamaAddress === "") {
    return "The current address is not valid. Enter one like http://127.0.0.1:11434.";
  }
  return ollamaIsLocal
    ? undefined
    : "This address is not on this Mac, so your text leaves it when you use Ollama.";
}

function ActiveProvider({ state }: { state: ConnectionsState }) {
  const { connections, listing, active, change, activate } = state;
  if (listing === "loading") {
    return null;
  }
  return (
    <div className="flex flex-col gap-2 text-sm">
      {connections.length === 0 ? (
        <p className="text-content-muted">
          Nothing is connected yet. Choose a provider in the main window.
        </p>
      ) : (
        <RadioGroup
          value={active?.provider ?? null}
          onChange={(provider) => void activate(provider)}
          className="flex flex-col gap-2"
        >
          <Label className="font-medium">Translate with</Label>
          {connections.map(({ id, provider }) => (
            <RadioField key={id} value={provider}>
              <RadioButton className="group flex items-center gap-2 outline-none">
                <span
                  aria-hidden="true"
                  className="size-4 rounded-full border border-border group-data-[focus-visible]:ring-2 group-data-[focus-visible]:ring-accent group-data-[selected]:border-4 group-data-[selected]:border-accent"
                />
                {providerName(provider)}
              </RadioButton>
            </RadioField>
          ))}
        </RadioGroup>
      )}
      {listing === "failed" && (
        <p role="alert">The connections could not be read.</p>
      )}
      {change.kind === "failed" && <p role="alert">{change.message}</p>}
    </div>
  );
}
