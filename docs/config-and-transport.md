# Configuration and Bridge transport behavior

Configuration uses TOML parsing and writing. Inline comments do not change values,
quoted `#` characters and escaped strings are preserved, and malformed values
(including quoted or misspelled booleans) fail configuration loading. Keep safety
settings as TOML booleans, for example:

```toml
[safety]
require_confirm_send_non_tty = true # require explicit confirmation
allow_force_send = false
```

Runtime defaults use this precedence, from highest to lowest:

1. Explicit CLI output/profile flags.
2. Nonempty `PMAIL_OUTPUT`, `PMAIL_PROFILE`, and `PMAIL_TIMEOUT` environment values.
3. Values in the configuration file.
4. Built-in defaults (`human`, `default`, and `30s`).

`PMAIL_OUTPUT` accepts `human`, `json`, or `plain`. `PMAIL_TIMEOUT` requires a
positive Go duration such as `100ms` or `30s`. Invalid nonempty output modes and
durations fail configuration loading. An empty environment variable leaves its
configured value unchanged. Environment defaults are applied when configuration
is loaded; they do not alter defaults persisted by initial setup.

## Trusting a Bridge IMAP or SMTP certificate

IMAP verifies the server certificate and configured hostname before logging in,
including connections to localhost or a loopback IP address. IMAP and SMTP use
the same certificate trust policy. When a Bridge certificate is not trusted by
the operating system, export its public CA/certificate and configure its PEM file
explicitly:

```toml
[bridge]
host = "127.0.0.1"
imap_port = 1143
smtp_port = 1025
tls_cert_file = "/absolute/path/to/bridge-cert.pem"
```

Only use the public certificate obtained from the Bridge instance you intend to
trust. This adds its certificate to normal system trust. Certificate validity and
hostname verification remain enabled; the configured host must match a name or
IP address in the certificate. The PEM file must provide trust for both endpoints
if their certificates differ. Every certificate block in the bundle must be
complete and parse as an X.509 certificate. An unreadable or invalid PEM file fails IMAP setup
before a connection is opened. The CLI reports these local trust configuration
failures as `config_error` (exit 3, `retryable: false`); correct the configuration
before retrying. IMAP certificate verification failures, including an untrusted
issuer, expired certificate, or hostname mismatch, also return `config_error`
(exit 3, `retryable: false`). Check the certificate's validity, whether
`bridge.host` matches its hostname or IP address, and `bridge.tls_cert_file` trust.
Connection interruptions and other transport failures remain retryable
`imap_connect_failed` errors (exit 4).

The PEM must be a regular file; named pipes and devices are
rejected before certificate parsing. Regular PEM bundles have no added size
limit, and symbolic links to regular files are supported.

Mail commands validate local certificate configuration before dialing IMAP
or reserving a fresh delivery receipt. SMTP and any draft-fallback IMAP
reconnection use the trust loaded for that command. Certificate file changes
take effect on the next command.

IMAP always requires STARTTLS, with TLS 1.2 or newer, before authentication.
If its TLS upgrade fails, IMAP closes the connection without sending further
protocol commands.

### SMTP security mode

Match the SMTP security mode shown in Bridge. By default the CLI reads the
SMTP greeting first and upgrades with STARTTLS when advertised. As before,
`tls_cert_file` makes that upgrade mandatory in this mode.

For SSL/TLS (implicit TLS), set `smtp_implicit_tls = true` under `[bridge]`.
The CLI verifies TLS before reading the greeting and never retries in another
mode. Neither the port nor the legacy `tls` field selects the mode. Both modes
use the same system roots, optional certificate file, hostname checks and
TLS 1.2 minimum, including on loopback. This applies to single sends, batches
and SMTP draft fallback. Receipt and recovery rules are unchanged.

`doctor` validates local trust once before checking TCP reachability. An unreadable
or malformed certificate file produces `doctor.config.tlsCertFileError` and
exit 3 even when both ports are closed. TCP results remain available. With
valid local trust, it verifies TLS on each connection without authenticating.
It reports remote certificate and protocol
failures in `doctor.bridge.tls` and exits with `bridge_unreachable` (4) unless
a config or auth prerequisite takes precedence (3). A reachable
SMTP port with a greeting timeout can indicate an implicit TLS listener.
Check the mode and port in Bridge. A peer without STARTTLS fails the default
TLS diagnostic even when the existing send policy permits it.

SMTP uses the configured operation timeout for connection establishment, server
responses, TLS, authentication, and message delivery. The default is 30 seconds.

## Header validation and delivery acknowledgement

From, recipient, subject, and extra-header values cannot contain CR or LF.
Extra-header names must be nonempty printable ASCII without spaces or colons.
Message bodies may contain line breaks. SMTP recipients can differ from the
visible `To` header when an internal draft fallback sends only to the account's
own address; the intended draft recipients remain in its message headers.

SMTP's successful final DATA response acknowledges acceptance. A later QUIT
failure does not turn that accepted send into a retryable failure. Errors before
that acknowledgement still return failure; a lost acknowledgement can leave the
server's acceptance uncertain, so inspect the mailbox before resending.

Successful TLS workflow tests use explicitly trusted loopback IMAP and SMTP
fixtures that never relay messages. These tests do not establish live Bridge
certificate configuration or delivery behavior.
