import type { Language, Operation, Tone } from "../translation/options";

export const maxExamples = 5;

export interface Term {
  text: string;
  /** Empty keeps the term as it is. */
  translation: string;
}

export interface Example {
  source: string;
  result: string;
}

export interface Profile {
  id: string;
  isBuiltIn: boolean;
  name: string;
  description: string;
  instructions: string;
  audience: string;
  formality: string;
  defaultTone: Tone;
  defaultOperation: Operation;
  sourceLanguage: Language;
  targetLanguage: Language;
  terms: Term[];
  examples: Example[];
  localOnly: boolean;
}

export interface ProfileList {
  profiles: Profile[];
  /** The id of the profile the next request uses. */
  selected: string;
}

export interface ProfilesApi {
  list(): Promise<ProfileList>;
  choose(id: string): Promise<void>;
  create(): Promise<Profile>;
  duplicate(id: string): Promise<Profile>;
  save(profile: Profile): Promise<void>;
  /** Takes the position to replace, which is needed only when the profile is full. */
  addExample(
    id: string,
    example: Example,
    replace: number | null,
  ): Promise<Profile>;
  delete(id: string): Promise<void>;
  /** Answers null when the user closes the file dialog. */
  importFile(): Promise<Profile | null>;
  exportFile(id: string): Promise<void>;
  onChange(listener: () => void): () => void;
}
