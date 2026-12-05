package editor

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type TerminalLauncher struct {
	Spec CommandSpec
}

func (l *TerminalLauncher) Launch(path string) error {
	if l.Spec.Name == "" {
		return fmt.Errorf("empty editor command")
	}
	switch runtime.GOOS {
	case "darwin":
		return l.launchDarwin(path)
	case "windows":
		if _, err := exec.LookPath("wt.exe"); err != nil {
			return fmt.Errorf("Windows Terminal (wt.exe) is required for terminal editors")
		}
		args := []string{"new-tab", "--startingDirectory", path, "--", l.Spec.Name}
		args = append(args, l.Spec.Args...)
		return startAndReap(exec.Command("wt.exe", args...))
	default:
		return l.launchLinux(path)
	}
}

func (l *TerminalLauncher) launchDarwin(path string) error {
	cmdLine := l.commandLine(path)

	switch DetectTerminal() {
	case TerminalGhostty:
		shCmd := fmt.Sprintf("cd %s && %s", shellQuote(path), l.commandLine(""))
		args := []string{"-n", "-a", "Ghostty", "--args", "-e", "sh", "-c", shCmd}
		return startAndReap(exec.Command("open", args...))
	case TerminalITerm:
		return startAndReap(exec.Command("osascript", "-e", iTermScript, cmdLine))
	case TerminalWezTerm:
		args := append([]string{"-a", "WezTerm", "--args", "start", "--cwd", path, "--", l.Spec.Name}, l.Spec.Args...)
		return startAndReap(exec.Command("open", args...))
	case TerminalKitty:
		args := append([]string{"-a", "kitty", "--args", "-d", path, l.Spec.Name}, l.Spec.Args...)
		return startAndReap(exec.Command("open", args...))
	case TerminalAlacritty:
		args := append([]string{"-a", "Alacritty", "--args", "--working-directory", path, "-e", l.Spec.Name}, l.Spec.Args...)
		return startAndReap(exec.Command("open", args...))
	default:
		return startAndReap(exec.Command("osascript", "-e", terminalScript, cmdLine))
	}
}

func (l *TerminalLauncher) launchLinux(path string) error {
	if DetectTerminal() == TerminalGhostty {
		if _, err := exec.LookPath("ghostty"); err == nil {
			args := append([]string{"-e", l.Spec.Name}, l.Spec.Args...)
			args = append(args, path)
			return startAndReap(exec.Command("ghostty", args...))
		}
	}

	terms := []string{"x-terminal-emulator", "gnome-terminal", "konsole", "alacritty", "kitty", "termite"}
	var term string
	for _, t := range terms {
		if _, err := exec.LookPath(t); err == nil {
			term = t
			break
		}
	}

	if term == "" {
		return fmt.Errorf("no terminal emulator found")
	}

	if term == "gnome-terminal" {
		args := append([]string{"--tab", "--working-directory", path, "--", l.Spec.Name}, l.Spec.Args...)
		return startAndReap(exec.Command(term, args...))
	}
	args := append([]string{"-e", l.Spec.Name}, l.Spec.Args...)
	args = append(args, path)
	return startAndReap(exec.Command(term, args...))
}

func (l *TerminalLauncher) commandLine(path string) string {
	parts := append([]string{l.Spec.Name}, l.Spec.Args...)
	if path != "" {
		parts = append(parts, path)
	}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		quoted = append(quoted, shellQuote(part))
	}
	return strings.Join(quoted, " ")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

const terminalScript = `on run argv
	set cmdText to item 1 of argv
	tell application "Terminal" to do script cmdText
end run`

const iTermScript = `on run argv
	set cmdText to item 1 of argv
	tell application "iTerm"
		if (count of windows) = 0 then
			create window with default profile
		end if
		tell current window
			create tab with default profile
			tell current session
				write text cmdText
			end tell
		end tell
	end tell
end run`
