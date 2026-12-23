import { toast, toastError } from "../overlay/toasts";

export function copyText(text: string, what?: string): void {
  navigator.clipboard.writeText(text).then(() => toast(what ? `${what} copied.` : "Copied."), toastError);
}
