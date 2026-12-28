import { useCallback, useEffect, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Connection, ConnectionsApi } from "./api";

export type ListingState = "loading" | "loaded" | "failed";

export type SignInState =
  | { kind: "idle" }
  | { kind: "waiting" }
  | { kind: "failed"; message: string };

export type SignOutState =
  | { kind: "idle" }
  | { kind: "running" }
  | { kind: "unconfirmed" }
  | { kind: "failed"; message: string };

export type ChangeState =
  | { kind: "idle" }
  | { kind: "running" }
  | { kind: "failed"; message: string };

export type ConnectionsState = ReturnType<typeof useConnections>;

const idle: SignInState = { kind: "idle" };

function upsert(connections: Connection[], next: Connection): Connection[] {
  const found = connections.some((connection) => connection.id === next.id);
  if (!found) {
    return [...connections, next];
  }
  return connections.map((connection) =>
    connection.id === next.id ? next : connection,
  );
}

export function useConnections(api: ConnectionsApi) {
  const [connections, setConnections] = useState<Connection[]>([]);
  const [listing, setListing] = useState<ListingState>("loading");
  const [signIn, setSignIn] = useState<SignInState>(idle);
  const [signOut, setSignOut] = useState<SignOutState>({ kind: "idle" });
  const [signIns, setSignIns] = useState(0);
  const [usagePage, setUsagePage] = useState<"idle" | "failed">("idle");
  const [change, setChange] = useState<ChangeState>({ kind: "idle" });
  const [listAttempt, setListAttempt] = useState(0);

  useEffect(() => {
    let active = true;
    api
      .list()
      .then((listed) => {
        if (active) {
          setConnections(listed);
          setListing("loaded");
        }
      })
      .catch(() => {
        if (active) {
          setListing("failed");
        }
      });
    return () => {
      active = false;
    };
  }, [api, listAttempt]);

  const refreshListing = useCallback(() => {
    setListAttempt((current) => current + 1);
  }, []);

  useEffect(() => api.onChange(refreshListing), [api, refreshListing]);

  // Go announces a change that worked, and the listener above lists again.
  const runChange = useCallback(
    async (start: () => Promise<void>) => {
      setChange({ kind: "running" });
      try {
        await start();
        setChange({ kind: "idle" });
      } catch (error) {
        const message = errorMessage(
          error,
          "The change could not be completed. Try again.",
        );
        setChange({ kind: "failed", message });
        refreshListing();
      }
    },
    [refreshListing],
  );

  const runSignIn = useCallback(
    async (start: () => Promise<Connection | "cancelled">) => {
      setSignOut({ kind: "idle" });
      setChange({ kind: "idle" });
      setSignIn({ kind: "waiting" });
      try {
        const outcome = await start();
        if (outcome !== "cancelled") {
          setConnections((current) => upsert(current, outcome));
          setSignIns((current) => current + 1);
        }
        setSignIn(idle);
      } catch (error) {
        const message = errorMessage(
          error,
          "Sign-in could not be completed. Try again.",
        );
        setSignIn({ kind: "failed", message });
      }
    },
    [],
  );

  const connectChatGPT = useCallback(
    () => runSignIn(() => api.connectChatGPT()),
    [api, runSignIn],
  );

  const enableChatGPTPlanUsage = useCallback(
    () => runSignIn(() => api.enableChatGPTPlanUsage()),
    [api, runSignIn],
  );

  const manageUsage = useCallback(async () => {
    try {
      await api.openChatGPTUsage();
      setUsagePage("idle");
    } catch {
      setUsagePage("failed");
    }
  }, [api]);

  const cancelSignIn = useCallback(async () => {
    try {
      await api.cancelChatGPT();
    } catch {
      // The sign-in is still open, so Cancel stays on screen to press again.
    }
  }, [api]);

  const signOutChatGPT = useCallback(
    async (connectionId: string) => {
      setSignOut({ kind: "running" });
      try {
        const outcome = await api.signOutChatGPT(connectionId);
        setConnections((current) =>
          current.filter((connection) => connection.id !== connectionId),
        );
        // A list requested before the sign-out would bring the account back.
        setListAttempt((current) => current + 1);
        setSignOut({ kind: outcome === "revoked" ? "idle" : "unconfirmed" });
      } catch (error) {
        const message = errorMessage(
          error,
          "Sign-out could not be completed. Try again.",
        );
        setSignOut({ kind: "failed", message });
      }
    },
    [api],
  );

  const acknowledgeWelcome = useCallback(
    async (connectionId: string) => {
      setConnections((current) =>
        current.map((connection) =>
          connection.id === connectionId && connection.chatgpt
            ? {
                ...connection,
                chatgpt: { ...connection.chatgpt, welcomePending: false },
              }
            : connection,
        ),
      );
      try {
        await api.acknowledgeChatGPTWelcome(connectionId);
      } catch {
        // Not saved, so the welcome shows again on the next launch.
      }
    },
    [api],
  );

  const chatgpt = connections.find(({ provider }) => provider === "chatgpt");
  const ollama = connections.find(({ provider }) => provider === "ollama");

  const activate = useCallback(
    (provider: string) => runChange(() => api.activate(provider)),
    [api, runChange],
  );

  const connectOllama = useCallback(
    () => runChange(() => api.connectOllama()),
    [api, runChange],
  );

  const disconnectOllama = useCallback(
    () => runChange(() => api.disconnectOllama()),
    [api, runChange],
  );

  const chooseChatGPT = async () => {
    if (chatgpt?.status === "connected") {
      await activate("chatgpt");
      return;
    }
    // Go selects the account unless the user chose another provider meanwhile.
    await connectChatGPT();
  };

  const chooseOllama = async () => {
    setSignIn(idle);
    await runChange(async () => {
      if (!ollama) {
        await api.connectOllama();
      }
      await api.activate("ollama");
    });
  };

  return {
    connections,
    active: connections.find(({ active }) => active),
    chatgpt,
    ollama,
    change,
    activate,
    connectOllama,
    disconnectOllama,
    chooseChatGPT,
    chooseOllama,
    listing,
    signIn,
    signIns,
    usagePage,
    signOut,
    refreshListing,
    connectChatGPT,
    enableChatGPTPlanUsage,
    manageUsage,
    cancelSignIn,
    signOutChatGPT,
    acknowledgeWelcome,
  };
}
