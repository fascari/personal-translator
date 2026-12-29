import { Button } from "react-aria-components";
import { controlStyle, OptionSelect } from "../OptionSelect";
import { languages, nameOf } from "./options";
import type { Language } from "./options";
import type { Composer } from "./useComposer";

interface Props {
  composer: Composer;
  detected: Language | undefined;
}

export function LanguageBar({ composer, detected }: Props) {
  const detectedName = detected && `${nameOf(languages, detected)} (detected)`;
  if (composer.operation !== "translate") {
    return <p className="text-sm text-content-muted">{detectedName}</p>;
  }
  return (
    <div className="flex min-w-0 items-center gap-1">
      <OptionSelect
        label="From"
        options={[
          { id: "detect", name: detectedName ?? "Detect language" },
          ...languages,
        ]}
        value={composer.source}
        onChange={composer.chooseSource}
      />
      <Button
        aria-label="Swap languages"
        onPress={composer.swap}
        className={controlStyle}
      >
        <span aria-hidden="true">⇄</span>
      </Button>
      <OptionSelect
        label="To"
        options={languages}
        value={composer.target}
        onChange={composer.chooseTarget}
      />
    </div>
  );
}
