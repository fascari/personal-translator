import { Button, Dialog, Heading, Modal, ModalOverlay } from "react-aria-components";
import { ChatGPTLogo } from "./ChatGPTLogo";

interface Props {
  isOpen: boolean;
  onDismiss: () => void;
}

export function ChatGPTWelcome({ isOpen, onDismiss }: Props) {
  return (
    <ModalOverlay
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) {
          onDismiss();
        }
      }}
      className="fixed inset-0 z-20 flex items-center justify-center bg-content/30"
    >
      <Modal className="w-80 rounded-lg border border-border bg-surface p-5 shadow-xl">
        <Dialog className="flex flex-col gap-3 outline-none">
          <ChatGPTLogo on="surface" />
          <Heading slot="title" className="text-base font-semibold">
            You're using your ChatGPT plan
          </Heading>
          <p className="text-sm text-content-muted">
            Requests from Personal Translator use your ChatGPT plan. You can
            review and manage your usage in ChatGPT settings.
          </p>
          <Button
            // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog has one action, so focus goes there when it opens
            autoFocus
            onPress={onDismiss}
            className="self-end rounded-md bg-accent px-4 py-1.5 text-sm font-medium text-on-accent outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-content data-[hovered]:opacity-90 data-[pressed]:opacity-80"
          >
            Got it
          </Button>
        </Dialog>
      </Modal>
    </ModalOverlay>
  );
}
