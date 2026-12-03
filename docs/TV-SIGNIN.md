# Signing in a TV by QR code (F035): threat model

[Русская версия](TV-SIGNIN_RU.md)

The computer sends a login key to TailSocks on a TV, the way a phone does. The protocol and all its limits come from
`appctr/setup*.go` of the Android app (commit `c2224f4b`). Only the sender is here; the receiver exists only in tests.
This is not HTTP: it has no redirects and no `http(s)` addresses. The login server address inside the payload is just
text, and the computer never connects to it.

## How it works

The TV shows a `TSP2:` code for 10 minutes (the old `TSP1:` is also read). The code holds a one-time X25519 public key,
16 bytes of secret, a relay number and up to three IPv4 addresses. The payload is encrypted with HPKE (X25519,
HKDF-SHA256, ChaCha20-Poly1305) to the TV's key. The whole code, including the secret, goes into the key derivation.
Every reply from the TV is confirmed by an HMAC that depends on this payload. After the reply "received", both screens
show the same six digits. The person at the TV decides, and has 3 minutes to do so.

## Where the request goes

- **Local network, TCP.** Only the addresses in the code: 10/8, 172.16/12, 192.168/16, 169.254/16, port 49152 or higher
  (1024 or higher in `TSP1`). Public addresses, 100.64/10, 127/8, IPv6 and names are not accepted. The layer opens the
  connection directly, without a proxy.
- **A relay, if the code has one and the TV did not answer on the local network.** The code holds only a number, so it
  cannot name a server of its own choosing. The list of relays from `tailcat.dev` is requested with a separate button
  that names this site. The question shows the servers found, and only those can be used. A separate process,
  `tailsocks-cat`, opens the one-time TailCat tunnel. It receives only the encrypted payload.
- **Proxies.** The proxies of accounts are never used, even if they are set in environment variables. `tailcat.dev` and
  the relay can be reached through the system proxy, and the question names it. A direct UDP connection of the tunnel
  goes without a proxy.
- **Kill switch.** The request bypasses all accounts and their kill switches, even if the exit node is protected. The
  question says so and names such accounts. If the state is unknown, the kill switch is assumed to be on. If it changes
  after the question, sending stops, and a new send needs a new answer. While TUN is on, or its state is unknown, the
  relay is unavailable, as TailCat is. The local connection then follows the system's routes.

## Who could get the key

| Who | What stops them | What is still possible |
|---|---|---|
| Another device on the network | Without the TV's private key they cannot read the payload or forge the reply | Learn that a send took place, or disturb it |
| The relay and `tailcat.dev` | They see only ciphertext inside WireGuard | Learn the IP address and the time, or fail to pass the data on |
| Someone who saw the TV's code | They cannot read our payload. Their own key would show different digits on the screen | Send **their own** key first. That is why you must compare the digits and reject a foreign key |
| **A fake code** | The question shows the name, the addresses and the method, but cannot verify whose screen it is | **The creator of the code gets the login key** and, when sending through a relay, the computer's IP addresses |
| Recording and replaying the payload | The TV accepts only one. The next session has other keys | Nothing |
| This user's programs, and the TV | We trust them | They can read the key. After login it is no longer needed |

The main risk is a fake code. Take the code only from the screen of your own TV, and compare the session name next to
it.

## How long the key stays valid

TailSocks does not store the key or write it anywhere: not to the log, not to the state snapshot, not into program
arguments. After you press "Send", the field is cleared, and a new attempt needs the key typed again. The TV deletes an
unconfirmed key after 3 minutes. **The key itself is not revoked by this.** It stays valid until it is used (if it is
one-time) or until the expiry set when it was created. The safest choice is a one-time key valid for one day:
Accounts, Admin console, Keys, New login key. API tokens (`tskey-api-...`) are not sent. An OAuth client secret
(`tskey-client-...`) can be sent, as on Android, but the question warns you: it gives more rights and often does not
expire.

## The result

Sending runs once and does not repeat by itself. The relay receives the same payload as the TV on the local network, so
the TV recognises it and will not accept it a second time. "Accepted" appears only after a confirmed reply from the TV.
If the data may have left but there is no reply, the result is **unknown**. Look at the TV screen and reject the key
there. If the TV has already received the payload, "Don't wait" on the computer does not cancel it.
