import { ModelsService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { ModelsApi } from "./api";

export const wailsModelsApi: ModelsApi = {
  async list(provider) {
    const { models, selected } = await ModelsService.List(provider);
    return { models: models ?? [], selected };
  },

  async choose(provider, model) {
    await ModelsService.Choose(provider, model);
  },
};
