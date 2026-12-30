import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { wailsConnectionsApi } from "./connections/wails";
import { wailsFallbacksApi } from "./fallbacks/wails";
import { wailsHistoryApi } from "./history/wails";
import { wailsModelsApi } from "./models/wails";
import { QuickPanel } from "./panel/QuickPanel";
import { wailsPanelApi } from "./panel/wails";
import { wailsProfilesApi } from "./profiles/wails";
import { SettingsView } from "./settings/SettingsView";
import { wailsSettingsApi } from "./settings/wails";
import { wailsTranslationApi } from "./translation/wails";
import { wailsUpdatesApi } from "./updates/wails";
import "./theme.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element in index.html");
}

function windowContent() {
  switch (window.location.hash) {
    case "#settings":
      return (
        <SettingsView
          api={wailsSettingsApi}
          connections={wailsConnectionsApi}
          fallbacks={wailsFallbacksApi}
          history={wailsHistoryApi}
          models={wailsModelsApi}
          profiles={wailsProfilesApi}
        />
      );
    case "#panel":
      return (
        <QuickPanel
          api={wailsPanelApi}
          connections={wailsConnectionsApi}
          profiles={wailsProfilesApi}
          translation={wailsTranslationApi}
        />
      );
    default:
      return (
        <App
          connections={wailsConnectionsApi}
          history={wailsHistoryApi}
          models={wailsModelsApi}
          panel={wailsPanelApi}
          profiles={wailsProfilesApi}
          settings={wailsSettingsApi}
          translation={wailsTranslationApi}
          updates={wailsUpdatesApi}
        />
      );
  }
}

createRoot(root).render(<StrictMode>{windowContent()}</StrictMode>);
