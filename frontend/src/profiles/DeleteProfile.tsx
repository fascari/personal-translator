import {
  Button,
  Dialog,
  DialogTrigger,
  Heading,
  Modal,
  ModalOverlay,
} from "react-aria-components";
import { primaryButton, secondaryButton } from "../translation/buttonStyles";

interface Props {
  name: string;
  onDelete: () => void;
}

export function DeleteProfile({ name, onDelete }: Props) {
  return (
    <DialogTrigger>
      <Button className={secondaryButton}>Delete…</Button>
      <ModalOverlay className="fixed inset-0 z-20 flex items-center justify-center bg-content/30">
        <Modal className="w-80 rounded-lg border border-border bg-surface p-5 shadow-xl">
          <Dialog
            role="alertdialog"
            className="flex flex-col gap-3 outline-none"
          >
            {({ close }) => (
              <>
                <Heading slot="title" className="text-base font-semibold">
                  Delete “{name}”?
                </Heading>
                <p className="text-sm text-content-muted">
                  You can't undo this. Export the profile first if you want to
                  keep a copy.
                </p>
                <div className="flex justify-end gap-2">
                  <Button onPress={close} className={secondaryButton}>
                    Cancel
                  </Button>
                  <Button
                    onPress={() => {
                      close();
                      onDelete();
                    }}
                    className={primaryButton}
                  >
                    Delete
                  </Button>
                </div>
              </>
            )}
          </Dialog>
        </Modal>
      </ModalOverlay>
    </DialogTrigger>
  );
}
