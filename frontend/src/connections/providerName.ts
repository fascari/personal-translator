const names = new Map([
  ["chatgpt", "ChatGPT"],
  ["ollama", "Ollama"],
]);

export function providerName(provider: string): string {
  return names.get(provider) ?? provider;
}
