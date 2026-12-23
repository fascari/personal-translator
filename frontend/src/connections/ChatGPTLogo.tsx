import blackLogo from "./chatgpt-logo-black.svg";
import whiteLogo from "./chatgpt-logo-white.svg";

const logos = {
  surface: { light: blackLogo, dark: whiteLogo },
  content: { light: whiteLogo, dark: blackLogo },
};

// The files are OpenAI's own, and its brand rules forbid recoloring them, so the
// logo switches file with the color scheme. `on` is the token of the background.
export function ChatGPTLogo({ on }: { on: keyof typeof logos }) {
  const { light, dark } = logos[on];
  return (
    <picture className="shrink-0">
      <source media="(prefers-color-scheme: dark)" srcSet={dark} />
      <img src={light} alt="" className="size-5" />
    </picture>
  );
}
