package terminal

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// handoffName is the process name a shell takes on after it starts, when
// that differs from its own. On Linux a shell keeps its name: a symlinked
// /bin/sh still shows as sh.
func handoffName(shell string) string { return "" }

func processName(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func processCwd(pid int) string {
	cwd, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil {
		return ""
	}
	return cwd
}

// loginShell reads the user's shell from /etc/passwd.
func loginShell(user string) string {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) == 7 && fields[0] == user {
			return fields[6]
		}
	}
	return ""
}

const fallbackShell = "/bin/bash"
