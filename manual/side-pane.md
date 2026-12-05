# The side pane

{{cmd:sidebar.toggle}} (or the button next to the window controls) shows the side pane. Its tabs are icons down its left edge, top to bottom:

| Tab | Shortcut | What it's for |
|---|---|---|
| [Agents](#agents) | {{key:sidebar.agents}} | every Claude Code in your shells: needs you, done, working or idle |
| [Files](#files) | {{key:sidebar.files}} | the focused shell's folder |
| [SSH](#ssh-hosts) | {{key:sidebar.ssh}} | hosts, keys, [git identities](#git-identities), tunnels |
| [AWS Profiles](#aws) | {{key:sidebar.aws}} | AWS CLI profiles |
| [Kubernetes](#kubernetes) | {{key:sidebar.kube}} | cluster resources and kubeconfig contexts |
| [Cloud Secrets](#cloud-secrets) | {{key:sidebar.secrets}} | AWS Secrets Manager, Parameter Store and Vault |
| [Snippets](#snippets) | {{key:sidebar.snippets}} | saved commands and runbooks |
| [Workspaces](#workspaces) | {{key:sidebar.workspaces}} | sets of tabs to open in one go |
| [Network](#network) | {{key:sidebar.network}} | listening ports and connections |
| [Processes](#processes) | {{key:sidebar.processes}} | what's running in your terminals |
| [History](#history) | {{key:sidebar.history}} | commands run in a shell |
| [Pinned output](#pins) | {{key:sidebar.pins}} | output you pinned to keep in view |
| [Findings](#findings) | {{key:sidebar.findings}} | security scanners' results (SARIF) for the shell's repository, and running a scan |
| [Share & Record](#share) | {{key:sidebar.share}} | Hide Secrets, recording, and saving a terminal's output |
| [Generate](#generate) | {{key:sidebar.generate}} | new SSH keys and passwords, from a form |

Hover an icon for the tab's name and shortcut. Pressing a tab's shortcut again closes the pane. Drag its right edge to resize it; double-click the edge for the default width. The **?** at the bottom of the icons opens this manual at the page for the tab you're on. The wrench above it opens [Command-line tools](#tools): which of kubectl, the AWS CLI, git and OpenSSH the tabs can use, and installing a missing one.

The cup above the wrench (a sun on Linux) is **Keep Awake**, like macOS's `caffeinate`: while it's on, the computer doesn't sleep, nor the screen dim or lock, when idle, so a long build, download or SSH session keeps going. It's for the whole app, so every window's button shows it lit; click it again to turn it off. It's off each time wtf starts, and quitting turns it off.

## Most tabs follow the focused shell

Files, Kubernetes, Cloud Secrets, Findings, the AWS "in use" marker and History all follow the pane you're typing in: click into another pane or tab and they switch with it.

## It only works while you look at it

- Nothing in the side pane runs while it's closed, and only the visible tab updates.
- Network and Processes pause while the window is in the background.
- So does wtf's own checking of what each shell runs and where it is (tab titles, address bar) and of `config.toml`; both catch up the moment a wtf window comes back to the front.
- Kubernetes reads a resource only when you expand its section.
- **⏸** in a tab's header, or {{cmd:sidebar.autoRefresh}}, stops background updates everywhere (same as `sidebar-auto-refresh = false`); tabs then load when opened and refresh when you press **↻**. "Paused · updated …" says how old the data is.
- `sidebar-refresh-interval` sets how often visible tabs update (3 seconds by default; Kubernetes waits at least 10).
