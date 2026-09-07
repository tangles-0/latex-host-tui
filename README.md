# latex-host-tui

A gorgeous, keyboard-first Go TUI for reading and sending **PGP-encrypted** messages on [latex-host](https://latex.gg).

Your secret key never leaves this machine. Auth is browser device approval — no passwords typed into the TUI.

## Features

- Device-code login (`/api/device/*`) with live polling
- Inbox / threads / decrypt-to-markdown view
- Reply (via reply-key API) and compose (paste recipient public key)
- Mute / unmute, settings, local token logout
- Navigation: **arrows**, **vim (hjkl / g / G / ^u / ^d)**, and **mouse** (click + wheel)

## Build

Requires Go 1.23+ (toolchain auto-downloads if needed).

```bash
# local binary → dist/latex-host-tui
make build

# all release targets
make release
```

Release archives are named `latex-host-tui-<os>-<arch>-<commit>.tar.gz` (Windows: `.zip`).

Push a branch named `release/<name>` (for example `release/v1.0.0`) to publish a GitHub Release. Notes are the commit subjects since the previous release.

## Run

```bash
./dist/latex-host-tui
```

On first launch you’ll get a **user code** — open the verification URL, sign in, approve the device. Then unlock your secret key with its passphrase.

Config & tokens live in `~/.config/latex-host-tui/` (mode `0700` / `0600`).

## Crypto

- Library: [ProtonMail gopenpgp v3](https://github.com/ProtonMail/gopenpgp) (OpenPGP.js–compatible)
- Decrypt: local secret key file (+ interactive passphrase)
- Encrypt: recipient public key from reply-key API or a pasted public key block
- Limits match latex-host: 128 KiB plaintext / 256 KiB ciphertext

## Privacy

- The server never sees message plaintext or your private key.
- The server **does** see that your account messaged a fingerprint, when, and approximate size.
- Public keys may contain User ID packets (name/email).
- Pairwise sender hashes are per-recipient; they are not global identities.
- Compromising your long-term secret key can expose previously downloaded ciphertext.

## Keys

| Key | Action |
|-----|--------|
| `j` / `↓` | down |
| `k` / `↑` | up |
| `h` / `←` / `esc` | back |
| `l` / `→` / `⏎` | open |
| `g` / `G` | top / bottom |
| `^u` / `^d` | page |
| `c` | compose |
| `r` | reply |
| `m` | mute |
| `s` | settings |
| `u` | unlock key |
| `R` | refresh |
| `^s` | send (compose) |
| `q` | quit |
