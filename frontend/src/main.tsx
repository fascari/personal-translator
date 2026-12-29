import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { wailsConnectionsApi } from "./connections/wails";
import { wailsHistoryApi } from "./history/wails";
import { wailsModelsApi } from "./models/wails";
import { wailsProfilesApi } from "./profiles/wails";
import { SettingsView } from "./settings/SettingsView";
import { wailsSettingsApi } from "./settings/wails";
import { wailsTranslationApi } from "./translation/wails";
import "./theme.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element in index.html");
}

const isSettingsWindow = window.location.hash === "#settings";

createRoot(root).render(
  <StrictMode>
    {isSettingsWindow ? (
      <SettingsView
        api={wailsSettingsApi}
        connections={wailsConnectionsApi}
        history={wailsHistoryApi}
        profiles={wailsProfilesApi}
      />
    ) : (
      <App
        connections={wailsConnectionsApi}
        history={wailsHistoryApi}
        models={wailsModelsApi}
        profiles={wailsProfilesApi}
        settings={wailsSettingsApi}
        translation={wailsTranslationApi}
      />
    )}
  </StrictMode>,
);
