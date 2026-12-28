import { useEffect, useRef } from "react";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";
import { ChatGPTRow } from "./ChatGPTRow";
import { ChatGPTSignOutNotice } from "./ChatGPTSignOutNotice";
import { ChatGPTWelcome } from "./ChatGPTWelcome";
import { ContinueWithChatGPT } from "./ContinueWithChatGPT";
import { OllamaRow } from "./OllamaRow";
import type { ConnectionsState } from "./useConnections";

const label = "Account and connections";
const secondaryButton =
  "rounded-md bg-surface-muted px-4 py-2 text-sm font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80";

interface Props {
  state: ConnectionsState;
  /** The local user, shown by name and by its first letter. */
  userName: string;
  onOpenSettings: () => void;
}

export function ConnectionsMenu({ state, userName, onOpenSettings }: Props) {
  const {
    chatgpt,
    ollama,
    change,
    activate,
    connectOllama,
    disconnectOllama,
    listing,
    signIn,
    signOut,
    refreshListing,
    connectChatGPT,
    cancelSignIn,
    signOutChatGPT,
    acknowledgeWelcome,
  } = state;

  const activeId = state.active?.id;
  const dialog = useRef<HTMLElement>(null);
  useEffect(() => {
    // A pressed button that leaves the menu takes the focus with it, and the
    // next Tab would then close the menu.
    if (document.activeElement === document.body) {
      dialog.current?.focus();
    }
  }, [listing, signIn.kind, signOut.kind, change.kind, activeId]);

  const isWelcomeOpen =
    chatgpt?.active === true && chatgpt.chatgpt?.welcomePending === true;
  const needsChatGPT =
    listing === "loaded" && chatgpt?.status !== "connected";

  return (
    <>
      <DialogTrigger
        onOpenChange={(isOpen) => {
          if (isOpen && listing === "loaded") {
            refreshListing();
          }
        }}
      >
        <Button
          aria-label={label}
          className="flex size-8 items-center justify-center rounded-full bg-surface-muted text-sm font-medium outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80"
        >
          <span aria-hidden="true">{initial(userName)}</span>
        </Button>
        <Popover
          placement="bottom end"
          className="w-72 rounded-lg border border-border bg-surface p-3 shadow-lg"
        >
          <Dialog
            ref={dialog}
            aria-label={label}
            className="flex flex-col gap-2 outline-none"
          >
            {userName !== "" && (
              <p className="text-sm font-semibold">{userName}</p>
            )}
            {chatgpt && (
              <ul>
                <ChatGPTRow
                  connection={chatgpt}
                  isSigningOut={signOut.kind === "running"}
                  isChanging={change.kind === "running"}
                  onSignOut={() => void signOutChatGPT(chatgpt.id)}
                  onUse={() => void activate("chatgpt")}
                />
              </ul>
            )}
            {listing === "failed" && (
              <div className="flex flex-col gap-2">
                <p role="alert" className="text-sm text-content">
                  The connections could not be read.
                </p>
                <Button onPress={refreshListing} className={secondaryButton}>
                  Try again
                </Button>
              </div>
            )}
            {signIn.kind === "waiting" ? (
              <div className="flex flex-col gap-2">
                <p className="text-sm text-content-muted">
                  Waiting for you in the browser…
                </p>
                <Button
                  onPress={() => void cancelSignIn()}
                  className={secondaryButton}
                >
                  Cancel
                </Button>
              </div>
            ) : (
              needsChatGPT && (
                <ContinueWithChatGPT onPress={() => void connectChatGPT()} />
              )
            )}
            <ChatGPTSignOutNotice signOut={signOut} />
            {signIn.kind === "failed" && (
              <p role="alert" className="text-sm text-content">
                {signIn.message}
              </p>
            )}
            {listing === "loaded" && (
              <ul className="border-t border-border">
                <OllamaRow
                  connection={ollama}
                  isChanging={change.kind === "running"}
                  onConnect={() => void connectOllama()}
                  onDisconnect={() => void disconnectOllama()}
                  onUse={() => void activate("ollama")}
                />
              </ul>
            )}
            {change.kind === "failed" && (
              <p role="alert" className="text-sm text-content">
                {change.message}
              </p>
            )}
            <Button
              onPress={onOpenSettings}
              className="flex items-center justify-between rounded-md px-2 py-1 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:bg-surface-muted"
            >
              Settings…
              <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
                ⌘,
              </kbd>
            </Button>
          </Dialog>
        </Popover>
      </DialogTrigger>
      <ChatGPTWelcome
        isOpen={isWelcomeOpen}
        onDismiss={() => {
          if (chatgpt) {
            void acknowledgeWelcome(chatgpt.id);
          }
        }}
      />
    </>
  );
}

function initial(name: string): string {
  const [first] = name.trim();
  return first?.toUpperCase() ?? "●";
}
