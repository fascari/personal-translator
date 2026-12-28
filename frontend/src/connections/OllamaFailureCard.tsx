export type OllamaFailure = "not_running" | "no_model";

interface Props {
  failure: OllamaFailure;
  address: string | undefined;
}

export function OllamaFailureCard({ failure, address }: Props) {
  return (
    <div
      role="alert"
      className="flex flex-col gap-2 rounded-lg border border-border bg-surface-muted p-3 text-sm"
    >
      {failure === "not_running" ? (
        <>
          <p className="font-semibold">Ollama isn't running</p>
          <p>
            {address
              ? `Nothing answered at ${address}. Open Ollama and translate again, or change the address in Settings.`
              : "Check the Ollama address in Settings."}
          </p>
        </>
      ) : (
        <>
          <p className="font-semibold">Ollama has no local model</p>
          <p>
            Run <code className="select-text">ollama pull &lt;model&gt;</code>{" "}
            in Terminal, then translate again. Cloud models are not used.
          </p>
        </>
      )}
    </div>
  );
}
