import { useEffect, useRef } from "react";
import type { PanelApi } from "./api";

/** Keeps the window as high as the element with this ref. */
export function usePanelHeight(api: Pick<PanelApi, "resize">) {
  const content = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const element = content.current;
    if (!element) {
      return;
    }
    let wanted = 0;
    let isSending = false;
    // One at a time, because two calls to Go can arrive in the other order.
    const send = async () => {
      if (isSending) {
        return;
      }
      isSending = true;
      let sent = 0;
      while (sent !== wanted) {
        sent = wanted;
        // The page still scrolls in a window that could not grow.
        await api.resize(sent).catch(() => undefined);
      }
      isSending = false;
    };
    const observer = new ResizeObserver(() => {
      wanted = Math.ceil(element.getBoundingClientRect().height);
      void send();
    });
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, [api]);
  return content;
}
