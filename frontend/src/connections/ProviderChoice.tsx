import { useEffect, useRef } from "react";
import { Button } from "react-aria-components";
import { secondaryButton } from "../translation/buttonStyles";
import { ContinueWithChatGPT } from "./ContinueWithChatGPT";
import type { ConnectionsState } from "./useConnections";

export function ProviderChoice({ state }: { state: ConnectionsState }) {
  const { signIn, change, cancelSignIn, chooseChatGPT, chooseOllama } = state;
  const isWaiting = signIn.kind === "waiting";
  const heading = useRef<HTMLHeadingElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  const wasWaiting = useRef(isWaiting);
  useEffect(() => {
    if (wasWaiting.current === isWaiting) {
      return;
    }
    wasWaiting.current = isWaiting;
    // The pressed button leaves the screen and takes the focus with it.
    if (document.activeElement === document.body) {
      (cancel.current ?? heading.current)?.focus();
    }
  }, [isWaiting]);

  return (
    <section
      aria-labelledby="provider-choice"
      className="m-auto flex w-72 flex-col gap-3 py-5 text-center text-sm"
    >
      <h2
        id="provider-choice"
        ref={heading}
        tabIndex={-1}
        className="text-lg font-semibold outline-none"
      >
        Choose what translates your text
      </h2>
      <p className="text-content-muted">You can change this later in Settings.</p>
      {isWaiting ? (
        <>
          <p className="text-content-muted">Waiting for you in the browser…</p>
          {/* Keyed, or React would turn it into the Ollama button and keep the focus there. */}
          <Button
            key="cancel"
            ref={cancel}
            onPress={() => void cancelSignIn()}
            className={`${secondaryButton} justify-center`}
          >
            Cancel
          </Button>
        </>
      ) : (
        <>
          <ContinueWithChatGPT onPress={() => void chooseChatGPT()} />
          <Button
            onPress={() => void chooseOllama()}
            isPending={change.kind === "running"}
            className={`${secondaryButton} justify-center`}
          >
            Use Ollama (local)
          </Button>
        </>
      )}
      {signIn.kind === "failed" && <p role="alert">{signIn.message}</p>}
      {change.kind === "failed" && <p role="alert">{change.message}</p>}
    </section>
  );
}
