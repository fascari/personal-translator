import { FallbacksService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import type { FallbacksApi } from "./api";

export const wailsFallbacksApi: FallbacksApi = {
  async list() {
    return (await FallbacksService.List()) ?? [];
  },

  async save(fallbacks) {
    await FallbacksService.Save([...fallbacks]);
  },

  onChange: onStateChange,
};
