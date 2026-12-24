import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { wailsConnectionsApi } from "./connections/wails";
import { wailsTranslationApi } from "./translation/wails";
import "./theme.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element in index.html");
}

createRoot(root).render(
  <StrictMode>
    <App connections={wailsConnectionsApi} translation={wailsTranslationApi} />
  </StrictMode>,
);
