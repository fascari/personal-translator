import { describe, expect, it } from "vitest";
import { detectLanguage } from "./detectLanguage";

describe("detectLanguage", () => {
  it.each([
    "Oi",
    "bom dia",
    "Eles nao pensam em aumentar o time de SRE cara, acho q tao estressado la ja...",
    "Vou revisar o PR amanhã",
    "da pra tentar esse build de novo, por favor?",
    "o deploy do checkout falhou de novo, vou fazer rollback do release",
    "VOCÊ VIU?",
    "manda o link https://example.com/the/new/one pra mim",
  ])("should recognize Portuguese in %j", (text) => {
    expect(detectLanguage(text)).toBe("pt-BR");
  });

  it.each([
    "Hey",
    "Should we follow what was done in this PR?",
    "I don’t think it's ready",
    "let me check with João and get back to you",
    "Could you please retry this?",
    "the café is closed today",
    "please check example.com",
    "can you look at https://example.com/para/voce/nao for me",
  ])("should recognize English in %j", (text) => {
    expect(detectLanguage(text)).toBe("en-US");
  });

  it.each([
    "",
    "   ",
    "LGTM",
    "deploy checkout-service",
    "12:30",
    "https://example.com/nao/para/voce",
    "@voce :thanks:",
    "`para nao`",
    "I think we should wait, mas vou falar com ele hoje",
  ])("should leave %j to the user", (text) => {
    expect(detectLanguage(text)).toBeUndefined();
  });
});
