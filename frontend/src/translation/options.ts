import type { Option } from "../OptionSelect";

export type Operation = "translate" | "improve" | "explain";
export type Tone = "casual" | "professional" | "formal";
export type Language = "pt-BR" | "en-US";

export const operations: readonly Option<Operation>[] = [
  { id: "translate", name: "Translate" },
  { id: "improve", name: "Improve" },
  { id: "explain", name: "Explain" },
];

export const tones: readonly Option<Tone>[] = [
  { id: "casual", name: "Casual" },
  { id: "professional", name: "Professional" },
  { id: "formal", name: "Formal" },
];

export const languages: readonly Option<Language>[] = [
  { id: "pt-BR", name: "Portuguese" },
  { id: "en-US", name: "English (US)" },
];

export function nameOf<Id extends string>(
  options: readonly Option<Id>[],
  id: Id,
): string {
  return options.find((option) => option.id === id)?.name ?? id;
}

/** Narrows a value that came from Go, and throws the message when it is not an option. */
export function known<Id extends string>(
  options: readonly Option<Id>[],
  value: string,
  message: string,
): Id {
  const option = options.find(({ id }) => id === value);
  if (!option) {
    throw new Error(message);
  }
  return option.id;
}

export function otherLanguage(language: Language): Language {
  return language === "pt-BR" ? "en-US" : "pt-BR";
}
