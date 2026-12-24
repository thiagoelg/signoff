import { createSignal, Show } from "solid-js";
import { api, type Login } from "~/api";
import { registerCommands } from "~/state";
import { Button, copyText, Field, openInBrowser, toastError } from "~/ui";
import { nextStep } from "./next";
import s from "./setup.module.css";

/** Asks which GitHub to log in to. */
export function ChooseHost(props: {
  first: boolean;
  problem?: string;
  onStart: () => void;
  onCancel: () => void;
}) {
  const [host, setHost] = createSignal(props.first ? "github.com" : "");
  const start = () => {
    api.logIn(host()).then(props.onStart, toastError);
  };
  registerCommands(() => [nextStep("Log in", start, () => host().trim() !== "")]);
  return (
    <>
      <Field
        label="Address"
        hint={props.first ? "For GitHub Enterprise, enter the address of your company's GitHub." : undefined}
        stacked
      >
        <input
          type="text"
          ref={(el) => queueMicrotask(() => el.select())}
          value={host()}
          placeholder="github.example.com"
          spellcheck={false}
          onInput={(e) => setHost(e.currentTarget.value)}
        />
      </Field>
      <Show when={props.problem}>
        <p class={s.problem}>{props.problem}</p>
      </Show>
      <div class={s.actions}>
        <Show when={!props.first}>
          <Button onClick={() => props.onCancel()}>Cancel</Button>
        </Show>
        <Button variant="main" keys="Enter" disabled={!host().trim()} onClick={start}>
          Log in
        </Button>
      </div>
    </>
  );
}

/** Shows the code of a login until the user has confirmed it on GitHub. */
export function ConfirmLogin(props: { login: Login; onCancel: () => void }) {
  const [opened, setOpened] = createSignal(false);
  const open = () => {
    if (props.login.code && props.login.page) {
      copyText(props.login.code, "Code");
      openInBrowser(props.login.page);
      setOpened(true);
    }
  };
  registerCommands(() => [nextStep("Copy the code and open GitHub", open, () => !!props.login.code)]);
  return (
    <Show when={props.login.code} fallback={<p>Asking {props.login.host} for a code…</p>}>
      <p>Enter this code on {props.login.host}, in your browser:</p>
      <output class={s.code}>{props.login.code}</output>
      <div class={s.actions}>
        <small role="status">{opened() ? "Waiting for GitHub…" : ""}</small>
        <Button onClick={() => props.onCancel()}>Cancel</Button>
        <Button variant="main" keys="Enter" icon="external" onClick={open}>
          Copy code and open GitHub
        </Button>
      </div>
    </Show>
  );
}
