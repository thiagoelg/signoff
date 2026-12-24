import { createSignal, For, Match, onSettled, Show, Switch } from "solid-js";
import { api, type Setup } from "~/api";
import { registerCommands } from "~/state";
import { Button, Card, HintHost, Logo, ProgressLine, Toasts, toastError } from "~/ui";
import { Install } from "./install";
import { ChooseHost, ConfirmLogin } from "./login";
import { nextStep } from "./next";
import s from "./setup.module.css";
import { Step } from "./step";

const CHECK_EVERY = 1000;

/** Leads through everything that is missing before Signoff can show the board. */
export function SetupWizard() {
  const [setup, setSetup] = createSignal<Setup>();
  onSettled(() => {
    void check();
    // The user installs tools and confirms the login outside of this window.
    const timer = setInterval(check, CHECK_EVERY);
    return () => clearInterval(timer);
  });
  async function check() {
    // While Signoff does not answer, the last state stays on the screen.
    const now = await api.setup().catch(() => undefined);
    if (now) {
      setSetup(now);
    }
  }
  return (
    <>
      <main class={s.page}>
        <div class={s.wizard}>
          <header>
            <Logo size={36} />
            <h1>Set up Signoff</h1>
            <p>Signoff uses the login of the GitHub CLI, so you never have to create a token.</p>
          </header>
          <Show when={setup()}>{(now) => <Steps setup={now()} check={check} />}</Show>
        </div>
      </main>
      <Toasts />
      <HintHost />
    </>
  );
}

function Steps(props: { setup: Setup; check: () => Promise<void> }) {
  const [adding, setAdding] = createSignal(false);
  const run = (request: Promise<void>) => request.then(props.check, toastError);
  const tools = () => props.setup.gh.found && props.setup.git.found;
  const accounts = () => props.setup.accounts;
  const downloading = () => {
    const d = props.setup.download;
    return d && !d.problem ? d : undefined;
  };
  const complete = () => tools() && accounts().length > 0 && !props.setup.login && !adding();
  const download = () => run(api.downloadGH());
  const cancel = () => {
    setAdding(false);
    run(api.cancelLogin());
  };
  const finish = () => {
    api.finishSetup().then(() => location.reload(), toastError);
  };
  registerCommands(() => [
    nextStep("Open Signoff", finish, complete),
    nextStep(
      "Download the GitHub CLI",
      download,
      () => !props.setup.gh.found && props.setup.gh.canDownload && !downloading(),
    ),
  ]);
  return (
    <Card>
      <ol class={s.steps}>
        <Step title="GitHub CLI" done={props.setup.gh.found} current={!props.setup.gh.found}>
          <Show when={props.setup.gh.canDownload} fallback={<Install tool={props.setup.gh} />}>
            <p>Signoff can download it from GitHub and keep it in its own folder.</p>
            <Show when={props.setup.download?.problem}>
              {(problem) => <p class={s.problem}>{problem()}</p>}
            </Show>
            <Show
              when={downloading()}
              fallback={
                <div class={s.actions}>
                  <Button variant="main" keys="Enter" icon="down" onClick={download}>
                    Download
                  </Button>
                </div>
              }
            >
              {(d) => <ProgressLine done={d().done} total={d().total} />}
            </Show>
            <Install tool={props.setup.gh} or />
          </Show>
        </Step>
        <Step
          title="Git"
          done={props.setup.git.found}
          current={props.setup.gh.found && !props.setup.git.found}
        >
          <p>Signoff reads the code of pull requests with it.</p>
          <Install tool={props.setup.git} />
        </Step>
        <Step title="Log in to GitHub" done={accounts().length > 0} current={tools()}>
          <Show when={accounts().length > 0}>
            <ul class={s.accounts}>
              <For each={accounts()}>
                {(account) => (
                  <li>
                    <strong>{account.name}</strong>
                    <span>{account.user}</span>
                  </li>
                )}
              </For>
            </ul>
          </Show>
          <Switch
            fallback={
              <div class={s.actions}>
                <Button icon="plus" onClick={() => setAdding(true)}>
                  Add another GitHub
                </Button>
                <Button variant="main" keys="Enter" onClick={finish}>
                  Open Signoff
                </Button>
              </div>
            }
          >
            <Match when={props.setup.login && !props.setup.login.problem && props.setup.login}>
              {(login) => <ConfirmLogin login={login()} onCancel={cancel} />}
            </Match>
            <Match when={!complete()}>
              <ChooseHost
                first={accounts().length === 0}
                problem={props.setup.login?.problem}
                onStart={() => props.check().then(() => setAdding(false))}
                onCancel={cancel}
              />
            </Match>
          </Switch>
        </Step>
      </ol>
    </Card>
  );
}
