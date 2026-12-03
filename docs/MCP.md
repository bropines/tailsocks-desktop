# MCP: TailSocks for AI agents

[Русская версия](MCP_RU.md)

> **Built, and tested on macOS (Go tests run with `-race`).** Permissions, questions and changes were tested against a
> fake layer. Tokens, questions and the change queue were also tested against the real layer, but without a running
> `tailscaled`. The app window was not opened. Nothing was tested with real MCP clients or on a real network. On
> Windows and Linux only the build was checked.

`tailsocks mcp` is an MCP server for Claude Code, Codex, Cursor and other clients. The client starts it as the
current user, talks to it over stdin and stdout, and closes the input when it no longer needs the server. It opens no
port. The server only passes calls on: the tools, the permissions and every check live in the `tailsocksd` layer.

## Access only with a token

**Nothing works without a token, not even reading or listing the tools.** This also applies to people who connected
the server earlier: instead of tools, the client gets an error that explains how to create a token. If an old
`tailsocks mcp` that knows nothing about tokens is still running after an update, the layer refuses it. Restart the
agent's program.

### Create and pass a token

1. Open **Settings → AI agents (MCP)** (the category is always visible). Turn on the switch there (the same switch is
   under **Experimental → AI agents by token (MCP)**), then press **Create**. Set a name, a permission level, the
   accounts and an expiry. It is best to create a separate token for each program.
   The switch under Experimental only shows the page. The permissions of tokens do not depend on it. If tokens exist,
   cannot be read, or it is unknown whether they exist, the page is visible without the switch.
2. The token (`tsmcp-...`, 256 bits from `crypto/rand`) is shown once. You can give it to the agent's program in one
   of two ways, but not both at once:
   - `TAILSOCKS_MCP_TOKEN_FILE`: the path to a file that holds the token. If other users can read the file,
     `--check` warns you, but the token still works, because they cannot connect to your layer anyway. On Windows
     the file permissions are not checked.
   - `TAILSOCKS_MCP_TOKEN`: the token itself.

   **The token is not accepted as an argument.** Other users could see it there, and it would stay in your shell
   history. Do not paste the token into the agent's chat.
3. Run `tailsocks mcp --check` with the same variables. It says in plain words whether everything works. It never
   prints the token.

### How tokens are stored

- The layer stores only the SHA-256 hash of the token, in `agents.json` with mode 0600, and compares hashes in constant
  time.
- If the file is damaged or unreadable, **every agent is refused**, with the real reason rather than "no tokens". Use
  "Delete all" to recover.
- The server sends nothing to an old layer that does not know tokens.
- Backups contain no tokens, and restoring a backup does not bring them back.

### Changing and deleting tokens

Deleting a token or restricting it needs no question, and takes effect at once, also for a server that is already
running and for a call that is waiting. Widening a token (a higher level, more accounts, a longer expiry) needs your
"yes".

A change that has already started cannot be stopped, but an agent whose token was changed or deleted never learns
its result.

If a token cannot be removed from the file, it stops working, and the error says it may come back after a restart. The
same happens when the new file is in place but the system did not confirm that it will survive a power loss. If the
file could only be deleted, the other tokens keep working until a restart, and that is reported too.

## Permission levels

Every tool has exactly one class. The classes are written in a single table and do not depend on any state, and a
test fails if a tool has no class. A tool calls the layer only with the calls recorded for it, so a new layer call is
not available to agents by itself.

| Level | Read | Normal | Dangerous |
|---|---|---|---|
| `read`: read only (default) | yes | no | no |
| `ask`: ask about every change | yes | question | question |
| `normal`: ask about dangerous changes | yes | yes | question |
| `full`: full access | yes | yes | yes |

- **Normal** tools do not weaken protection, open nothing and never undo a stop made by the user. They make protection
  stricter, save files that were received, or measure something.
- **Dangerous** tools are all the others, including everything that can open a way around a protected exit node. This
  includes stopping `tailscaled` or restarting it under protection: while it restarts, the proxies are closed and
  programs may connect directly. Choosing a different exit node is dangerous too: the traffic would go somewhere other
  than where the user sent it.
- **A stop made by the user.** Starting an account and connecting it to the network are dangerous: the user may have
  stopped it on purpose. On `ask` and `normal`, only the user's "yes" to that very call can undo the stop. On `full`
  the user allowed it in advance, and the question shown when choosing `full` says so. If the user presses "Stop"
  while an agent is changing that account, the stop runs last. If they press it while a question is waiting, the
  "yes" no longer works.
- **`full`** also allows going around a protected exit node. The question shown when choosing this level lists these
  ways.

### What is not available at any level

- The agent never receives private keys, auth keys, tokens, passwords, login links or TailCat secrets. There are no
  tools that read or set them.
- The agent cannot create, see or change a token, change its own level, turn MCP on, or answer a TailSocks question.
  There are also no tools for logging in, logging out, deleting an account, TUN, managing this computer from a phone
  or managing other devices from it, signing for Tailnet Lock, the ByeDPI program, or extra arguments.
- If TailSocks itself would ask about a risk while looking up a name (the request would go around a protected exit
  node), the tool refuses. It cannot agree on the user's behalf.
- TailSocks ports that are closed to the tailnet stay closed. The agent does not open proxies on the local network, and
  they still require a password.

## What an agent can do

Each action is one of the same layer calls that the app and the CLI use, with the same checks and refusals. The tools
do not depend on the switches under Experimental: those only show pages.

| Tool | Class | What it does |
|---|---|---|
| `turn_on_kill_switch` | normal | Turns the kill switch on. A running account is restarted once, and until then it was not protected. Refuses if the account could not start (it would start again), or if a change from a paired device is not yet confirmed (it would be kept). This can also be done in the app |
| `block_incoming` | normal | Blocks incoming connections |
| `close_proxies_to_tailnet`, `close_other_ports` | normal | Close the proxies and the other ports of this computer to the tailnet |
| `save_received_files` | normal | Saves the waiting Taildrop files to the folder the user chose |
| `send_file` | dangerous | Sends one file of this computer to another device through Taildrop. The agent can give any path, and the file is read at send time |
| `ping_device`, `check_network` | normal | One connectivity check to a device; a network check |
| `start_account`, `stop_account` | dangerous | Starts or stops an account |
| `connect_account`, `disconnect_account` | dangerous | Connects to or disconnects from the network, like `tailscale up` and `down` |
| `select_exit_node`, `clear_exit_node` | dangerous | Picks an exit node that is available now, or gives it up |
| `turn_off_kill_switch`, `set_kill_switch_exceptions` | dangerous | Turns the kill switch off, or changes its exceptions |
| `set_network_options` | dangerous | Subnets of other devices, the local network outside the exit node, the network's DNS |
| `allow_incoming` | dangerous | Allows incoming connections |
| `open_proxies_to_tailnet`, `open_other_ports` | dangerous | Open the proxies and other ports to the tailnet. If a proxy has no password, the question warns about it |
| `set_proxy_ports`, `set_dns_servers` | dangerous | Change the proxy ports and the DNS servers |
| `look_up_name` | dangerous | Looks a name up in DNS. It changes nothing, but the DNS servers see the name, and the agent could put something it read into it |
| `set_serve` | dangerous | Adds or removes one Serve entry: a local server becomes reachable by the devices of the tailnet. Never uses Funnel. A target that is not on this computer, goes through a proxy, or replaces an entry is refused: only the user decides that. The question shows the target and what it opens |
| `set_funnel` | dangerous | Turns Funnel on or off for one port: the entries of that port are opened to **the whole internet**. The question says so and names the port and each entry |
| `share_folder`, `unshare_folder` | dangerous | Opens or closes one Taildrive folder. The home folder, system folders and the TailSocks data folder are refused. The question shows every folder that would be opened |
| `start_tailcat`, `stop_tailcat` | dangerous | Starts or stops a TailCat tunnel. It belongs to no account and goes around the exit node and the kill switch. The question shows the forwards, the targets, who can use it and what protects it not |
| `set_node_options` | dangerous | The exit node, subnets, app connector, tags, peer relay, posture and SSH of this device. Only what is named is changed; lists replace the old ones |
| `set_allowed_networks` | dangerous | Replaces the networks the kill switch lets past the exit node. A running account is restarted once |

**Not yet available:** changing the proxy for the login server, the admin console and the policy (reading them is
possible). Everything else from the third-stage list exists.

New changes are looked at first. The layer asks `tailscaled` (or itself) for a plan, which changes nothing, shows what
the plan says in the question, and only after a "yes" makes the one change. It cannot accept, for the user, a risk that
the text of the question does not cover. For Serve these are "to the tailnet" and "the name in certificate logs", and
for Funnel also "to the internet". Everything else (a target outside the computer, a proxy, replacing an entry,
Services) is refused with the code `user_must_ask`.

For `send_file` the agent may give any path to a file that exists, can be read and is not a folder (otherwise there is
an error). The file is opened and read only while it is sent, in the Taildrop queue. On `ask` and `normal` the question
shows the full path, the file size, the device and the account, and warns that the file will leave this computer. On
`full` there is no question.

### How a change goes through

1. The layer checks the token, the level, the account and the parameters, and builds a plan: one call and everything it
   depends on. If everything is already so, the answer says `"changed": false`, with no question.
2. If a "yes" is needed, the app shows a question. The home screen, the "AI agents (MCP)" page and a notification (if
   notifications are on, without details) tell you that it is waiting. **It never opens by itself**, so that it cannot
   be answered by accident. The question names the agent, the account, the exact parameters and the risk, in the same
   words as the app. Agent and account names are shown in full, and if the short account names are the same, the ID is
   shown too. It contains no free text from the agent: DNS server addresses (at most four) and the name to look up are
   already checked, what you see is what is sent, and for sending a file the exact full path, the size, the device and
   the account are shown. A question that is too long is not asked, and the agent gets a refusal with the reason. If
   the app does not know a tool or a parameter, the only possible answer is a refusal.
3. The layer takes the account's queue, builds the plan again and compares it with the earlier one. If anything in the
   account has changed since the call began, even if it was changed back, nothing is done. The layer checks the token
   once more and, at the same moment, writes the start of the change to the journal. Between the check and the change,
   neither the user nor a paired phone can change the account. Measurements do not use the queue. One exception: the
   layer itself may stop the account at that moment for protection, and that stop does not wait for the queue. Also, the
   settings in the plan may lag slightly behind `tailscaled`.
4. A "yes" works once, and only for this call. There is no "always allow": that is what the levels are for.

If the user refuses or does not answer within 2 minutes, closes the app, changes the token or the account, if the agent
cancels the call, or if the layer restarts, nothing is done and the agent learns the reason. If the app is not running,
the agent is refused at once. The app does not start by itself. Each agent can have only one question open, and all
agents together three. If the user refuses one token three times in a row, that token gets no new questions for 2
minutes, and its calls get an error with the reason and the time the pause ends. The counter and the pause are kept in
memory for each token separately, and a "yes" resets the series of refusals. Other clients may wait less than two
minutes. If the client cancels the call, the question disappears.

Once a change has started, the server does not say "nothing was done" unless it is sure. "Nothing changed" means the
layer refused before changing anything. After any other error, a timeout or a lost connection, the result is `unknown`:
read the state first, and only then repeat. Success means the call finished. It may take a few more seconds for the
state to change.

**The journal** holds the last 200 changes and, separately, the last 200 other calls: the time, the token, the tool, the
account and the result. Reads, refusals and measurements never push changes out, and a change that has not finished
pushes nothing out. It holds no arguments, answers or secrets. The same reads and refusals in a row are merged into one
entry. Changes are never merged. A change is written before it starts, so after a crash it remains with the result
"unknown".

## What an agent can see

| Tool | What the answer contains |
|---|---|
| `list_accounts` | Accounts: state, user, own address, exit node, proxy addresses, problem |
| `get_health` | The account's problem, the link to the control server, `tailscaled` warnings |
| `list_devices` | Devices: name, ID, system, addresses, whether online; search by name |
| `get_exit_nodes` | The selected exit node, the available ones and the suggested one |
| `get_exit_node_protection` | The account's kill switch, its exceptions and what it does now. TUN is not included |
| `get_device_path` | How `tailscaled` reaches a device right now: directly, through a relay, or not at all. It sends nothing, so it cannot say whether a device that has been silent for a long time is reachable |
| `list_file_transfers` | Taildrop files: names, devices, sizes and states |
| `read_logs` | Cleaned log lines of an account or of the layer. The layer log is available only to a token for all accounts |
| `check_setup` | The same as `tailsocks doctor`, but without account warnings (those are in `get_health`). If the token is not for all accounts, only the checks of its accounts are shown |
| `get_live_state` | Whether the user wants the account running and what is really happening; running since when, the home relay, how many devices are reachable and by which path, traffic |
| `get_exposure` | What the account opens and to whom: Serve and Funnel entries (port, kind and who can connect), proxies and ports, what the computer itself offers. Only the number of subnets and exception ports. No addresses, paths or targets. Paused entries and TailCat are not shown |
| `get_tailnet_lock` | Whether signatures are checked, whether this device is signed and may sign, the number of trusted keys and the devices that were dropped. No keys, and signing is impossible |
| `get_serve` | The account's Serve and Funnel: device name, whether HTTPS is available, which Funnel ports the network allows or why not, entries, paused entries and hosted Services. `null` and "unknown" do not mean "off" |
| `list_taildrive` | The folders this computer shares (name, state, who can read and change) and the folders of other devices (by path, in pages) |
| `list_tailcat` | TailCat tunnels, their states, forwards, targets and relays. **No addresses, keys or PSKs**, only "has an address" and the number of keys |
| `get_node_options` | What the account offers as a node: exit node, subnets, app connector, tags, peer relay port, posture, SSH, and whether the server approved it |
| `get_allowed_networks` | The networks the kill switch lets past the exit node, and the networks of other VPNs on this computer |
| `get_login_proxy` | How the account reaches the control server: the mode and the proxy address **without the password** (only "password is set"), which proxy is used now, ignored environment proxies, ByeDPI |
| `get_admin_profiles` | Admin console profiles: ID, name, kind, whether it can be changed, whether a secret is stored. No tokens, secrets, client IDs or server addresses |
| `get_policy` | The text of the tailnet ACL policy and its details (revision, place, lock) for one profile. Keys and secrets in the text are hidden. Changing the policy or the console is not possible |

### How answers behave

- `tools/list` shows only the tools available at the current level. If the level changes, the server sends
  `notifications/tools/list_changed` after the next call.
- Accounts that are not in a token's list do not exist for it: it does not even see their names. In the layer's
  messages their IDs and quoted names are replaced. If a change is saved but not confirmed everywhere, such a token
  gets no details, because they may concern other accounts. If there are several accounts, give the ID or the exact
  name. With no name, an unknown name or an ambiguous name, the call returns an error with a list of options. An
  answer about one account always names it. In an answer about several, the account is named in each entry that
  belongs to it. The layer log belongs to no account.
- Reading and actions that need no question work with the window closed, but the `tailsocksd` layer must be running.
  If it is not, the server returns the error `layer_not_running`. Accounts can run without it, so this error does not
  mean they are off. The server reconnects on every call, so there is no need to restart it.
- "Unknown" is not "off" and not "empty". If data is missing, the answer has an error with a reason, `unknown`,
  `null`, or simply no field.
- Lists come in parts of at most 200 entries and roughly 40 KB. `left_out` says what is missing and how to get it.
  Long text is cut, and `[cut]` stands at the end.

### What is hidden, and what is shown

- **Not shown:** keys, tokens, passwords, login links, the contents of files, and the folders where they are kept. The
  path to the home folder is replaced by `~` in messages. If another path leads to it, only its name is hidden, and
  only if it has at least four characters. Secrets are recognised by their shape, as in the logs
  ([redact.go](../go/internal/redact/redact.go)), including `tsmcp-...` tokens, TailCat addresses and keys, pairing
  links and codes, and TV codes. A six-digit code stays visible if the word `code` is not next to it. If a secret is
  written in an unusual way, it may remain.
- **Shown, as in the CLI by default:** the account's user (often an email address) and the addresses of devices in the
  network. Without them you cannot tell which account or device is meant. What the CLI does not show by default is not
  shown here either: the owners of devices, public addresses on the path to them, the control server address and the
  allowed networks of the kill switch.
- `tailscaled` remembers the exit node suggestion. This matters only for its automatic choice, and TailSocks does not
  turn it on. For `check_setup` the layer runs `tailscaled --version`, as it does for `tailsocks doctor`.

## Threat model

- **What the token and the level protect against:** mistakes of the agent, for example if text it read has tricked it,
  and one agent getting the rights of another. The layer checks them, so a restarted or modified `tailsocks mcp`
  cannot get around them through MCP calls.
- **What they do not protect against:** a malicious program of the same user. The layer trusts the user's programs,
  and such a program can talk to it directly, without MCP. A token is not a sandbox. No other restrictions were added
  to the layer protocol because of MCP. If an agent can run commands itself, it can run `tailsocks` and go around the
  token. The only way to forbid that is in the settings of its own program.
- **An MCP client may send answers to the model provider.** TailSocks does not control that. If this data must not be
  passed on, do not create a token.
- Names, messages and log lines can be set by other devices and programs. Every answer says that this is data and not
  instructions, and `untrusted_fields` lists such fields. Their length is limited. A model can still obey foreign
  text, so choose the lowest level that is enough.
- The MCP hints (`readOnlyHint`, `destructiveHint`, `openWorldHint`) come from the same table, but they are only
  advice for the client. The checks do not depend on them.

## Setting up clients

TailSocks does not change client settings. A ready example without the token can be copied from the "AI agents (MCP)"
page. In the examples below, replace `/path/to/tailsocks` and `/path/to/token` with full paths. `tailsocks` sits next to
`tailsocksd`; on macOS it is `TailSocks.app/Contents/MacOS/tailsocks`. In JSON on Windows, every `\` in a path is
written twice: `C:\\TailSocks\\tailsocks.exe`. The settings format depends on the client version, so check its
documentation.

Claude Code:

```bash
claude mcp add --transport stdio --env TAILSOCKS_MCP_TOKEN_FILE=/path/to/token tailsocks -- /path/to/tailsocks mcp
```

Codex, `~/.codex/config.toml`:

```toml
[mcp_servers.tailsocks]
command = "/path/to/tailsocks"
args = ["mcp"]
env = { TAILSOCKS_MCP_TOKEN_FILE = "/path/to/token" }
```

Cursor (`~/.cursor/mcp.json`), Claude Desktop (`claude_desktop_config.json`) and Gemini CLI
(`~/.gemini/settings.json`):

```json
{
  "mcpServers": {
    "tailsocks": {
      "command": "/path/to/tailsocks",
      "args": ["mcp"],
      "env": { "TAILSOCKS_MCP_TOKEN_FILE": "/path/to/token" }
    }
  }
}
```

VS Code, `.vscode/mcp.json`:

```json
{
  "servers": {
    "tailsocks": {
      "type": "stdio",
      "command": "/path/to/tailsocks",
      "args": ["mcp"],
      "env": { "TAILSOCKS_MCP_TOKEN_FILE": "/path/to/token" }
    }
  }
}
```

To use another data folder, pass `["--root", "FOLDER", "mcp"]`. First run `tailsocks mcp --check` with the same
variable (and the same `--root`, if you need one), then ask the agent to call `list_accounts`.

## Protocol

JSON-RPC 2.0, one message per line, at most 1 MiB. Only protocol messages go to stdout. Errors of a call are returned
in the response, and stderr gets only the error that made the server exit. Without access, `tools/list` returns the
error `-32001` with a reason. A read in the layer takes at most 30 seconds. A call with a question and a change takes up
to 5 minutes, after which its result is unknown. The client may cancel a call. At most four calls run at once, and the
others wait. The answer is JSON in a text block. There is no copy in `structuredContent`, so that the size is not
doubled.

Supported protocol versions: `2025-11-25`, `2025-06-18` and `2024-11-05`. If a client asks for another one, the server
offers the newest of those that is not newer than the one requested, and if there is none, the oldest.

- `2025-03-26` is not supported, because it requires message batches. For a client that asks for it, the server offers
  `2024-11-05`. The specification says a server SHOULD offer the newest version, but such a client does not know it.
- `2026-07-28`, the current protocol version, has no `initialize`, and the server does not support it. A client that
  also knows older versions first calls `server/discover`. On the error `-32601` it falls back to `initialize`, as the
  [specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio#backward-compatibility)
  describes. A client that knows only `2026-07-28` will not work.

What is known about clients as of 2026-12-01 (**none of them was run**):

| Client | Source | What is known |
|---|---|---|
| Claude Code 2.1.332 | strings in the program | Knows `2025-11-25`, `2025-06-18` and `2024-11-05`; has `server/discover` and the fallback to `initialize` |
| opencode | strings in the program | Knows the same three versions |
| Codex | sources on GitHub (`main`) | Uses the old mode for stdio by default. The `rmcp` library knows all three versions, but its sources were read on `main`, not in version 3.6.0, which Codex uses |
| Cursor, VS Code, Claude Desktop, Gemini CLI | none | Not checked |
