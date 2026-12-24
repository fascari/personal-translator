import { useState } from "react";
import type { TranslationApi } from "./api";
import { ResultPane } from "./ResultPane";
import { SourcePane } from "./SourcePane";
import { useTranslation } from "./useTranslation";

export function TranslationView({ api }: { api: TranslationApi }) {
  const [source, setSource] = useState("");
  const { state, translate } = useTranslation(api);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <SourcePane
        text={source}
        onChange={setSource}
        onTranslate={() => void translate(source)}
        isTranslating={state.kind === "streaming"}
        hasResult={state.kind === "done"}
      />
      <ResultPane state={state} />
    </div>
  );
}
