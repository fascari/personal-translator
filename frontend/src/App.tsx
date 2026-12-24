import type { ConnectionsApi } from "./connections/api";
import { ConnectionsMenu } from "./connections/ConnectionsMenu";
import type { TranslationApi } from "./translation/api";
import { TranslationView } from "./translation/TranslationView";

interface AppProps {
  connections: ConnectionsApi;
  translation: TranslationApi;
}

export function App({ connections, translation }: AppProps) {
  return (
    <main className="flex h-screen flex-col">
      <header className="grid grid-cols-[1fr_auto_1fr] items-center px-4 py-2">
        <h1 className="col-start-2 text-sm font-semibold">Translate</h1>
        <div className="justify-self-end">
          <ConnectionsMenu api={connections} />
        </div>
      </header>
      <TranslationView api={translation} />
    </main>
  );
}
