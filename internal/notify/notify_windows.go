package notify

import (
	"os"
	"os/exec"
	"syscall"
)

// The texts come from the environment, so that nothing in them can run as a command.
// Windows shows notifications only for programs it knows, and PowerShell is one of them.
const script = `$manager = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
$toast = $manager::GetTemplateContent('ToastText02')
$texts = $toast.GetElementsByTagName('text')
[void]$texts.Item(0).AppendChild($toast.CreateTextNode($env:SIGNOFF_TITLE))
[void]$texts.Item(1).AppendChild($toast.CreateTextNode($env:SIGNOFF_BODY))
$program = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
$manager::CreateToastNotifier($program).Show([Windows.UI.Notifications.ToastNotification, Windows.UI.Notifications, ContentType = WindowsRuntime]::new($toast))`

type Notifier struct{}

func New() (*Notifier, error) { return &Notifier{}, nil }

func (*Notifier) Show(note Note) error {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "SIGNOFF_TITLE="+note.Title, "SIGNOFF_BODY="+note.Body)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
