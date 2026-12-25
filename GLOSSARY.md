# Proton Mail Bridge

These terms describe how a mail client connects to Proton Mail Bridge.

## Language

**Bridge account**
A mail account available through Proton Mail Bridge, identified by the exact username Bridge supplies.

**Bridge password**
The password Bridge generates for a mail client to access a Bridge account over IMAP and SMTP.
_Avoid_ Proton account password, SMTP-only password

**Bridge endpoint**
The host and port where Bridge accepts connections for a particular mail protocol.

**Current Bridge account**
The Bridge account the CLI would use for a mail operation. An explicit account selection takes precedence over the last login and the configured default.
