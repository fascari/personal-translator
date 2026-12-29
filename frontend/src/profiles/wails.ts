import { ProfilesService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { ProfileDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { Option } from "../OptionSelect";
import { onStateChange } from "../stateChanges";
import { languages, operations, tones } from "../translation/options";
import type { Profile, ProfilesApi } from "./api";

function known<Id extends string>(
  options: readonly Option<Id>[],
  value: string,
): Id {
  const option = options.find(({ id }) => id === value);
  if (!option) {
    throw new Error("The profiles could not be read.");
  }
  return option.id;
}

function toProfile(dto: ProfileDTO): Profile {
  return {
    ...dto,
    defaultTone: known(tones, dto.defaultTone),
    defaultOperation: known(operations, dto.defaultOperation),
    sourceLanguage: known(languages, dto.sourceLanguage),
    targetLanguage: known(languages, dto.targetLanguage),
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
