export type Update =
  | { status: "idle" }
  | { status: "checking" }
  | { status: "current"; version: string }
  | { status: "available"; version: string }
  | { status: "installing"; version: string }
  | { status: "check_failed"; message: string }
  | { status: "install_failed"; version: string; message: string };

export interface UpdatesApi {
  state(): Promise<Update>;
  install(): Promise<void>;
  dismiss(): Promise<void>;
  openDownloadPage(): Promise<void>;
  onChange(listener: () => void): () => void;
}
