import type { Language } from "./options";

// Words of both languages, such as "a", "as", "do", "no", "me" and "time", are left out.
const portuguese = new Set(
  `ainda agora ali algo alguem alguma amanha antes aqui assim ate bem blz boa bom bora cara
  coisa com como da dai das de deixa dele dela depois desse dessa deu disso do dos e ela
  ele eles em entao era essa esse esta estao estou eu faz fazer fica foi galera gente hoje
  isso ja la mais mas mesmo meu minha muito na nada nao nas nem neste nos nossa nosso num
  numa obrigada obrigado oi ok ola ontem os ou para pela pelo pode pq pra pro q qual quando
  que quem quero sao se sem ser seu sim so sobre soh sua ta tambem tao tb tem tenho ter to
  tu tudo tudo uma um umas uns vai vamos vc vcs voce voces vou`.split(/\s+/),
);
const english = new Set(
  `about after already also an and any are at be because been before but by can can't could
  did didn't does doesn't doing don't for from get going good got had has have he hello her
  hey hi him his how i i'd i'll i'm i've if in into is isn't it it's its just let let's like
  make maybe more my need not now of on or our out please she should so some thanks that
  that's the their them then there these they think this to today tomorrow up us was we
  we're were what when where which who why will with won't would yeah yes yesterday you
  you're your`.split(/\s+/),
);
for (const shared of ["do", "e", "me", "no", "ok", "so", "to"]) {
  portuguese.delete(shared);
  english.delete(shared);
}

const notProse = /https?:\/\/\S+|[a-z0-9-]+(?:\.[a-z0-9-]+)+|`[^`]*`|[@#]\S+|:[a-z0-9_+-]+:/giu;
const word = /[\p{L}\p{N}]+(?:'\p{L}+)*/gu;
const portugueseLetter = /[ãõçâêôáàéíóú]/u;

/** How much stronger one language must be, so a mixed text is left to the user. */
const confidence = 2;

/** Answers undefined when the text does not clearly look like one language. */
export function detectLanguage(text: string): Language | undefined {
  const words =
    text.replace(notProse, " ").replaceAll("’", "'").toLowerCase().match(word) ??
    [];
  let pt = 0;
  let en = 0;
  for (const written of words) {
    const plain = written.normalize("NFD").replace(/\p{M}/gu, "");
    if (portuguese.has(plain) || portugueseLetter.test(written.normalize("NFC"))) {
      pt += 1;
    } else if (english.has(written)) {
      en += 1;
    }
  }
  if (pt > en * confidence) {
    return "pt-BR";
  }
  return en > pt * confidence ? "en-US" : undefined;
}
