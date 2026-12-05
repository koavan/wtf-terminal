# API requests

An API tab sends HTTP requests and shows their responses, next to your terminals. It's a tab like any other: split it beside a shell, put it in a group, move it to another window.

## Opening one

- {{mac:⌥⌘T|other:Ctrl+Alt+Shift+A}}, or **New API Tab** in the {{mac:Shell menu|other:window menu}}.
- Right-click the **+** on the tab strip → **New API Tab**.
- Right-click a tab → **New API Tab to the Right**.
- The command palette: **New API Tab**.

Nothing runs in an API tab until you press **Send**.

## Writing a request

Pick the method, type the URL and press **Send**, `Return` in the URL field, or {{mac:⌘↩|other:Ctrl+Return}} anywhere in the tab. A URL without `http://` or `https://` goes over `http://`, as with curl.

- **Params** lists the URL's query string. Edit it in either place and the other follows. Untick a parameter to leave it out without deleting it.
- **Headers** works the same way. The values of credential headers (`Authorization`, `Cookie`, and names containing `token`, `secret`, `password`, `api-key` or `session`) are masked; click the eye to see one.
- **Body** is sent as written. **Content-Type** sets that header for you, and **Format JSON** indents the body ({{mac:⌘Z|other:Ctrl+Z}} undoes it).
- **Variables** are values you write once and use anywhere in the request as `{{name}}`: in the URL, a parameter, a header or the body. For example, a `TOKEN` variable and an `Authorization: Bearer {{TOKEN}}` header, or a `base` variable and the URL `{{base}}/users`. They're filled in when you press **Send**, and in **Copy as curl** and **Run in Shell**. A request that uses a variable that isn't listed, is ticked off or is empty isn't sent: the response area says which one. Opening **Variables** adds a row for each name the request uses but doesn't list yet. Values of names like `TOKEN`, `PASSWORD`, `SECRET` or `API_KEY` are masked like credential headers.

## Variables and what is saved

Variables belong to their tab, and come with it when you duplicate it or move it to another window. A credential variable's value is never saved: after a restart it's there, empty, to fill in again. But a credential header that holds only variables, like `Authorization: Bearer {{TOKEN}}`, **is** saved as written, since the secret is in the variable, not the header. So keep tokens in variables, and after a restart there's only one value to fill in.

## The response

The status, how long it took, its size and the protocol, then the body, the headers or the details. JSON is indented (**Pretty**, keeping the key order and numbers exactly as sent) or shown as it came (**Raw**). {{mac:⌘F|other:Ctrl+Shift+F}} finds in the response. Bodies over 20 MB are cut off, and a body that isn't text is described rather than shown. A request waits up to 5 minutes; **Cancel** stops it sooner.

Redirects are followed; the response says where it finally came from.

- **Filter** (next to Body, for JSON responses) shows just part of it. Type a path: `.users` for a key, `.users[0]` for the first item (`[-1]` for the last), `.users[].name` for the name of every item, and `.["a key"]` for a key with spaces or dots. The result is indented JSON, in the order it came. A path that doesn't match says why, e.g. `no key "nmae" in .users[0]`. The filter stays when you send again, so you can watch one field change.
- **Details** shows where the time went: DNS lookup, TCP connect, TLS handshake, waiting for the first byte and the download, then the server's address, the protocol and any redirects. For HTTPS it also shows the TLS version, cipher and whether the certificate was checked, and the certificate itself: who it's for, its names, its issuer and when it expires (with a warning if it already has), then the rest of the chain. A reused connection has no DNS, connect or TLS time. With redirects, the phases are the last request's.
- **Save…** writes the body to a file exactly as it came, under a name taken from the URL. That includes responses that aren't text, such as images or archives, which aren't shown.

## Recent requests

**Recent Requests**, in the menu next to **Send** ({{mac:⋯|other:⋮}}), lists the last 50 requests sent from any API tab, newest first, with their status and how long ago. A request sent again moves to the top rather than being listed twice. Pick one to load it into this tab. **Clear History** empties the list.

The history is kept on disk with your session, under the same rule: credential header and variable values are left out. When you load a request, a variable left out of the history keeps the value it has in this tab, so a `TOKEN` you've filled in once carries over. Requests with bodies over 256 KB aren't kept.

## curl

The menu next to **Send** ({{mac:⋯|other:⋮}}):

- **Copy as curl**: the request as a curl command. If it carries credentials, the clipboard empties after 30 seconds (see [Privacy](#privacy)).
- **Run in Shell**: types the curl command into an idle shell in the same tab, or a new tab. The command, credentials included, goes into that shell's history.
- **Paste curl Command**: fills in the request from a curl command on the clipboard. Pasting one into the URL field does the same.
- **Skip TLS Certificate Checks (-k)**: for servers with self-signed certificates. The response says so while it's on.

Pasted commands can be multi-line, use `-H`, `-d`/`--data-raw`/`--data-binary`/`--json`, `-u user:password`, `-X`, `-G`, `-b`, `-A`, `-k` and the usual output options. wtf refuses a command rather than send something different from what curl would: forms (`-F`), files (`-d @file`), proxies and other auth schemes are reported, not dropped. Shell variables like `$TOKEN` or `${TOKEN}` become variables (`{{TOKEN}}`), listed under **Variables** for you to fill in. Variables inside single quotes stay as written, as in the shell. Other expansions, like `${TOKEN:-x}` or `$(…)`, are refused, and so is `-u` with variables: send an `Authorization` header instead.

## What is saved

API tabs come back with your session: method, URL, parameters, headers, body and variables. **Credential header and variable values are not saved**: after a restart, they're there with empty values to fill in again (see **Variables and what is saved**, above). Responses aren't saved. [Hide Secrets](#secrets) hides tokens in responses on screen and when copied.
