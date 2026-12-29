import { ProfilesService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { ProfileDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import { known, languages, operations, tones } from "../translation/options";
import type { Profile, ProfilesApi } from "./api";

const unreadable = "The profiles could not be read.";

function toProfile(dto: ProfileDTO): Profile {
  return {
    ...dto,
    defaultTone: known(tones, dto.defaultTone, unreadable),
    defaultOperation: known(operations, dto.defaultOperation, unreadable),
    sourceLanguage: known(languages, dto.sourceLanguage, unreadable),
    targetLanguage: known(languages, dto.targetLanguage, unreadable),
    terms: dto.terms ?? [],
    examples: dto.examples ?? [],
  };
}

export const wailsProfilesApi: ProfilesApi = {
  async list() {
    const { profiles, selected } = await ProfilesService.List();
    return { profiles: (profiles ?? []).map(toProfile), selected };
  },

  async choose(id) {
    await ProfilesService.Choose(id);
  },

  async create() {
    return toProfile(await ProfilesService.Create());
  },

  async duplicate(id) {
    return toProfile(await ProfilesService.Duplicate(id));
  },

  async save(profile) {
    await ProfilesService.Save(profile);
  },

  async addExample(id, example, replace) {
    return toProfile(await ProfilesService.AddExample(id, example, replace));
  },

  async delete(id) {
    await ProfilesService.Delete(id);
  },

  async importFile() {
    const imported = await ProfilesService.Import();
    return imported && toProfile(imported);
  },

  async exportFile(id) {
    await ProfilesService.Export(id);
  },

  onChange: onStateChange,
};
