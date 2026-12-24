import { api } from "~/api";
import { toastError } from "../overlay/toasts";

/** Shows a web page in the default browser. The window of Signoff has no login to GitHub. */
export function openInBrowser(url: string): void {
  api.openLink(url).catch(toastError);
}

/** Makes every link to another site open in the default browser, also with the middle button. */
export function sendLinksToBrowser(): void {
  const send = (e: MouseEvent) => {
    const link = (e.target as Element).closest<HTMLAnchorElement>('a[href^="http"]');
    if (link && link.origin !== location.origin && e.button < 2 && !e.defaultPrevented) {
      e.preventDefault();
      openInBrowser(link.href);
    }
  };
  document.addEventListener("click", send);
  document.addEventListener("auxclick", send);
}
