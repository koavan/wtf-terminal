package terminal

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runIntegrated starts `shell` with the integration installed and a scratch
// HOME, feeds it input, and returns everything it printed.
func runIntegrated(t *testing.T, shell string, home map[string]string, input string, until string) string {
	t.Helper()
	out, _, _ := runIntegratedHome(t, shell, home, input, until)
	return out
}

// runIntegratedHome is runIntegrated that also returns the scratch HOME and
// the running session.
func runIntegratedHome(t *testing.T, shell string, home map[string]string, input string, until string) (string, string, *Session) {
	t.Helper()
	if _, err := exec.LookPath(shell); err != nil {
		t.Skipf("%s not installed", shell)
	}
	dir := t.TempDir()
	if err := installIntegration(dir); err != nil {
		t.Fatal(err)
	}
	homeDir := t.TempDir()
	for name, body := range home {
		if err := os.WriteFile(filepath.Join(homeDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	env := []string{"HOME=" + homeDir, "PATH=/usr/bin:/bin", "TERM=xterm-256color", "LANG=en_US.UTF-8"}
	args, extra := integrate(dir, shell)
	sess, err := startSession("it", spawnOptions{
		Shell: shell, Args: args, Cwd: homeDir, Cols: 120, Rows: 40,
		Env: append(env, extra...),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Close only hangs up; wait for the shell to exit too. On its way out it
	// may still write to HOME (zsh saves its history there), and the scratch
	// directories, cleaned up after this, can't be removed while it does.
	t.Cleanup(func() {
		sess.Close()
		select {
		case <-sess.Done:
		case <-time.After(10 * time.Second):
			ps, _ := exec.Command("ps", "-o", "pid,ppid,pgid,stat,wchan,command", "-g", strconv.Itoa(sess.cmd.Process.Pid)).CombinedOutput()
			t.Errorf("shell didn't exit after hang-up; its process group:\n%s", ps)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var out bytes.Buffer
	wait := func(want string) {
		for !strings.Contains(out.String(), want) {
			select {
			case chunk, ok := <-sess.Output:
				if !ok {
					t.Fatalf("shell exited before %q appeared:\n%q", want, out.String())
				}
				out.Write(chunk)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %q:\n%q", want, out.String())
			}
		}
	}
	wait("\x1b]133;A\x07") // first prompt
	if _, err := sess.Write([]byte(input)); err != nil {
		t.Fatal(err)
	}
	wait(until)
	return out.String(), homeDir, sess
}

// marks extracts the OSC 133/633 prompt and command marks, in order.
func marks(out string) []string {
	var got []string
	for _, m := range allMarks(out) {
		if !strings.HasPrefix(m, "633;P;") {
			got = append(got, m)
		}
	}
	return got
}

// envReports returns the context variables reported at each prompt.
func envReports(out string) []string {
	var got []string
	for _, m := range allMarks(out) {
		if v, ok := strings.CutPrefix(m, "633;P;WtfEnv="); ok {
			got = append(got, v)
		}
	}
	return got
}

// allMarks extracts the OSC 133/633 sequences, in order.
func allMarks(out string) []string {
	var got []string
	for {
		i := strings.Index(out, "\x1b]")
		if i < 0 {
			return got
		}
		out = out[i+2:]
		j := strings.IndexByte(out, '\x07')
		if j < 0 {
			return got
		}
		if seq := out[:j]; strings.HasPrefix(seq, "133;") || strings.HasPrefix(seq, "633;") {
			got = append(got, seq)
		}
		out = out[j+1:]
	}
}

func TestBashIntegration(t *testing.T) {
	out := runIntegrated(t, "/bin/bash",
		map[string]string{
			".bash_profile": `export FROM_PROFILE=yes
PROMPT_COMMAND='LAST_STATUS=$?'
`,
		},
		"false\recho \"profile=$FROM_PROFILE last=$LAST_STATUS\"\rexit\r",
		"profile=yes last=1",
	)

	got := strings.Join(marks(out), " | ")
	want := "133;A | 633;E;false | 133;C | 133;D;1 | 133;A | " +
		`633;E;echo "profile=$FROM_PROFILE last=$LAST_STATUS" | 133;C`
	if !strings.HasPrefix(got, want) {
		t.Fatalf("marks:\n got  %s\n want %s...", got, want)
	}
}

func TestBashEscapesCommandLine(t *testing.T) {
	out := runIntegrated(t, "/bin/bash", nil, "echo 'a;b\\c'\r", "\x1b]133;C\x07")
	for _, m := range marks(out) {
		if strings.HasPrefix(m, "633;E;") {
			if m != `633;E;echo 'a\x3bb\\c'` {
				t.Fatalf("command line mark = %q", m)
			}
			return
		}
	}
	t.Fatalf("no command line mark in %q", out)
}

func TestBashReportsEnv(t *testing.T) {
	out, home, _ := runIntegratedHome(t, "/bin/bash",
		map[string]string{".bash_profile": "export PATH=/usr/bin:/bin AWS_PROFILE='a;b' AWS_ACCESS_KEY_ID=AKIASECRET\n"},
		"export KUBECONFIG=/k\r",
		`KUBECONFIG=/k\x0a`, // only in a report; the echoed input has no \x0a
	)
	reports := envReports(out)
	home, _ = filepath.EvalSymlinks(home) // /var → /private/var on macOS
	want := `PWD=` + home + `\x0aPATH=/usr/bin:/bin\x0aKUBECONFIG=/k\x0aAWS_PROFILE=a\x3bb\x0aWTF_AWS_ENV_KEYS=1\x0a`
	if reports[len(reports)-1] != want {
		t.Fatalf("reports %q\nwant last %q", reports, want)
	}
}

func TestZshReportsEnvAfterUserHooks(t *testing.T) {
	// A precmd hook from .zshrc that changes the environment, like direnv's.
	zshrc := "export PATH=/usr/bin:/bin\nautoload -Uz add-zsh-hook\nlate() { export TF_WORKSPACE=late }\nadd-zsh-hook precmd late\n"
	out, home, _ := runIntegratedHome(t, "/bin/zsh", map[string]string{".zshrc": zshrc}, "true\r", `TF_WORKSPACE=late\x0a`)
	reports := envReports(out)
	home, _ = filepath.EvalSymlinks(home) // /var → /private/var on macOS
	want := `PWD=` + home + `\x0aPATH=/usr/bin:/bin\x0aTF_WORKSPACE=late\x0a`
	if reports[len(reports)-1] != want {
		t.Fatalf("reports %q\nwant last %q", reports, want)
	}
}

func TestZshIntegration(t *testing.T) {
	out := runIntegrated(t, "/bin/zsh",
		map[string]string{".zshrc": "export FROM_ZSHRC=yes\n"},
		"false\recho \"zshrc=$FROM_ZSHRC\"\r",
		"zshrc=yes",
	)
	got := strings.Join(marks(out), " | ")
	want := "133;A | 633;E;false | 133;C | 133;D;1 | 133;A | " + `633;E;echo "zshrc=$FROM_ZSHRC" | 133;C`
	if !strings.HasPrefix(got, want) {
		t.Fatalf("marks:\n got  %s\n want %s...", got, want)
	}
}

var (
	oscSeq = regexp.MustCompile("\x1b\\][^\x07]*\x07")
	csiSeq = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")
)

// historyLines returns the lines `listHistory` printed (tagged "H:"). The
// invisible prompt marks can share a line with output, and so can bash 5's
// bracketed-paste switch (ESC[?2004l, then CR), so drop them first.
func historyLines(out string) []string {
	var lines []string
	out = csiSeq.ReplaceAllString(oscSeq.ReplaceAllString(out, ""), "")
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		l = l[strings.LastIndex(l, "\r")+1:]
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "H:"); ok {
			lines = append(lines, strings.TrimSpace(rest))
		}
	}
	return lines
}

// In zsh the left side of a pipe can't see the history, so go via a file.
const listHistory = "history > ~/h.txt; sed 's/^/H:/' ~/h.txt\recho DONE-$((1+1))\r"

// The "clear history" key sequence removes this session's commands from
// the shell's history, without running a visible command, and leaves the
// history file's earlier entries alone — including after the shell exits
// and saves its history.
func TestClearHistoryKey(t *testing.T) {
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			histFile := ".bash_history"
			if strings.HasSuffix(shell, "zsh") {
				histFile = ".zsh_history"
			}
			home := map[string]string{
				".zshrc":        "HISTSIZE=100\nSAVEHIST=100\nHISTFILE=~/.zsh_history\n",
				".bash_profile": "HISTSIZE=100\nHISTFILE=~/.bash_history\n",
				histFile:        "echo old-cmd-from-file\n",
			}
			input := "echo first-cmd\recho second-cmd\r" + ClearHistoryKeys + "echo after-cmd\r" + listHistory
			out, homeDir, sess := runIntegratedHome(t, shell, home, input, "DONE-2")

			lines := strings.Join(historyLines(out), "\n")
			if strings.Contains(lines, "first-cmd") || strings.Contains(lines, "second-cmd") {
				t.Fatalf("history still lists this session's commands:\n%s", lines)
			}
			if !strings.Contains(lines, "old-cmd-from-file") || !strings.Contains(lines, "after-cmd") {
				t.Fatalf("history lost saved or later commands:\n%s", lines)
			}
			for _, m := range marks(out) {
				if strings.HasPrefix(m, "633;E;") && !strings.Contains(m, "echo") && !strings.Contains(m, "history") {
					t.Fatalf("something other than the typed commands was reported: %q", m)
				}
			}

			// Exit; the shell saves its history. The file must keep the old entry.
			if _, err := sess.Write([]byte("exit\r")); err != nil {
				t.Fatal(err)
			}
			go func() {
				for range sess.Output {
				}
			}()
			select {
			case <-sess.Done:
			case <-time.After(10 * time.Second):
				t.Fatal("shell didn't exit")
			}
			saved, _ := os.ReadFile(filepath.Join(homeDir, histFile))
			if !strings.Contains(string(saved), "old-cmd-from-file") {
				t.Fatalf("the history file lost its earlier entries:\n%s", saved)
			}
			if strings.Contains(string(saved), "first-cmd") {
				t.Fatalf("the cleared command was saved anyway:\n%s", saved)
			}
		})
	}
}

// Without the clear, history lists earlier commands (so the test above
// really shows the clearing working).
func TestHistoryListsCommandsWithoutClear(t *testing.T) {
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			home := map[string]string{".zshrc": "HISTSIZE=100\n", ".bash_profile": "HISTSIZE=100\n"}
			out := runIntegrated(t, shell, home, "echo first-cmd\r"+listHistory, "DONE-2")
			found := false
			for _, l := range historyLines(out) {
				found = found || strings.Contains(l, "first-cmd")
			}
			if !found {
				t.Fatalf("history doesn't list the earlier command: %q", historyLines(out))
			}
		})
	}
}

// agent-status: claude gets wtf's status hooks through --settings, except
// with its own --settings or --plugin-dir, or a user's own claude function.
// A stand-in claude in HOME; the shell exits before running anything if
// another claude would run (macOS's /etc/zprofile reorders PATH, so PATH is
// set in .zshrc).
func TestClaudeWrapper(t *testing.T) {
	fake := "#!/bin/sh\necho \"ARGS:$*\"\n"
	for _, tc := range []struct {
		shell, rc string
		own       bool
	}{
		{"bash", ".bash_profile", false},
		{"zsh", ".zshrc", false},
		{"bash", ".bash_profile", true},
		{"zsh", ".zshrc", true},
	} {
		for _, set := range []bool{true, false} {
			name := tc.shell
			if tc.own {
				name += "/own"
			}
			if !set {
				name += "/off"
			}
			t.Run(name, func(t *testing.T) {
				rc := "PATH=$HOME:$PATH\n"
				if tc.own {
					rc += "claude() { echo MINE; }\n"
				}
				home := map[string]string{tc.rc: rc, "s.json": "{}", "claude": fake}
				if set {
					// Exported before the integration loads, as wtf does.
					home[".zshenv"] = "export WTF_AGENT_SETTINGS=$HOME/s.json\n"
					home[".bash_profile"] = "export WTF_AGENT_SETTINGS=$HOME/s.json\n" + home[".bash_profile"]
				}
				input := "chmod +x ~/claude; [ \"$(/usr/bin/which claude)\" = \"$HOME/claude\" ] || exit; " +
					"claude a b; claude --plugin-dir p x; claude --settings=y z; echo DONE_$((1+1))\n"
				out, homeDir, _ := runIntegratedHome(t, tc.shell, home, input, "DONE_2")
				var want []string
				switch {
				case tc.own:
					want = []string{"MINE", "MINE", "MINE"}
				case set:
					want = []string{"ARGS:--settings " + homeDir + "/s.json a b", "ARGS:--plugin-dir p x", "ARGS:--settings=y z"}
				default:
					want = []string{"ARGS:a b", "ARGS:--plugin-dir p x", "ARGS:--settings=y z"}
				}
				var got []string
				osc := regexp.MustCompile(`\x1b\][^\x07]*\x07`)
				for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
					line = osc.ReplaceAllString(line, "")
					if strings.HasPrefix(line, "ARGS:") || line == "MINE" {
						got = append(got, line)
					}
				}
				if strings.Join(got, "|") != strings.Join(want, "|") {
					t.Errorf("got %q, want %q", got, want)
				}
			})
		}
	}
}

// agent-status adds wtf's Codex lifecycle hook to a codex invocation, unless
// the user already defines a codex function. The hook is scoped to that run.
func TestCodexWrapper(t *testing.T) {
	fake := "#!/bin/sh\nprintf 'ARG:%s\\n' \"$@\"\n"
	for _, tc := range []struct {
		shell, rc string
		own       bool
	}{
		{"bash", ".bash_profile", false},
		{"zsh", ".zshrc", false},
		{"bash", ".bash_profile", true},
		{"zsh", ".zshrc", true},
	} {
		t.Run(tc.shell+map[bool]string{true: "/own"}[tc.own], func(t *testing.T) {
			rc := "PATH=$HOME:$PATH\n"
			if tc.own {
				rc += "codex() { echo MINE; }\n"
			}
			home := map[string]string{tc.rc: rc, "codex": fake}
			hook := `"/tmp/wtf mcp codex-hook"`
			home[".zshenv"] = "export WTF_CODEX_HOOK='" + hook + "'\n"
			home[".bash_profile"] = "export WTF_CODEX_HOOK='" + hook + "'\n" + home[".bash_profile"]
			out, _, _ := runIntegratedHome(t, tc.shell, home,
				"chmod +x ~/codex; [ \"$(/usr/bin/which codex)\" = \"$HOME/codex\" ] || exit; codex hello; echo DONE_$((1+1))\n", "DONE_2")
			if tc.own {
				if !strings.Contains(out, "MINE") {
					t.Fatalf("user function did not win: %q", out)
				}
				return
			}
			for _, event := range []string{"SessionStart", "UserPromptSubmit", "PermissionRequest", "PostToolUse", "Stop", "Interrupt", "SessionEnd", "SubagentStart", "SubagentStop"} {
				want := "ARG:hooks." + event + "=[{hooks=[{type=\"command\",command=\"/tmp/wtf mcp codex-hook\"}]}]"
				if !strings.Contains(out, want) {
					t.Errorf("missing %s in %q", event, out)
				}
			}
			if want := "ARG:hooks.PreToolUse=[{matcher=\"^request_user_input$\",hooks=[{type=\"command\",command=\"/tmp/wtf mcp codex-hook\"}]}]"; !strings.Contains(out, want) {
				t.Errorf("missing the question hook in %q", out)
			}
			if !strings.Contains(out, "ARG:hello") {
				t.Errorf("missing original argument: %q", out)
			}
		})
	}
}
