import type { ConnectionsApi } from "./connections/api";
import { ChatGPTFailureCard } from "./connections/ChatGPTFailureCard";
import { ChatGPTPlanBar } from "./connections/ChatGPTPlanBar";
import { ConnectionsMenu } from "./connections/ConnectionsMenu";
import { useConnections } from "./connections/useConnections";
import type { TranslationApi } from "./translation/api";
import { TranslationView } from "./translation/TranslationView";

interface AppProps {
  connections: ConnectionsApi;
  translation: TranslationApi;
}

export function App({ connections, translation }: AppProps) {
  const state = useConnections(connections);
  return (
    <main className="flex h-screen flex-col">
      <header className="grid grid-cols-[1fr_auto_1fr] items-center px-4 py-2">
        <h1 className="col-start-2 text-sm font-semibold">Translate</h1>
        <div className="justify-self-end">
          <ConnectionsMenu state={state} />
        </div>
      </header>
      <TranslationView
        api={translation}
        signIns={state.signIns}
        onFailure={state.refreshListing}
        renderFailure={({ kind }) =>
          kind === "other" ? null : (
            <ChatGPTFailureCard
              failure={kind}
              hasAccount={state.chatgpt !== undefined}
              onManageUsage={() => void state.manageUsage()}
            />
          )
        }
      />
      <ChatGPTPlanBar state={state} />
    </main>
  );
}
