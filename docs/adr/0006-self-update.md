# ADR 0006 · Self-update

- Status: accepted (2026-12-23)

## Context

Updating meant remembering how devtooltui was installed, or downloading an
archive by hand. Until now nothing built in used the network.

## Decision

`devtooltui update` installs the latest stable release; `--check` only
reports it. It is a subcommand, like the other actions, not a root flag.

- **Network only on request.** Neither the TUI nor any other command looks
  for updates.
- **Managed installs are not touched.** Overwriting a file that belongs to
  Homebrew, Scoop, dpkg, rpm or apk would leave their records wrong, so the
  command to run is shown. The same goes for `go install`. Development builds
  are refused.
- **The latest tag comes from the `/releases/latest` redirect.** It skips
  pre-releases and has no API rate limit or token.
- **Verification.** Everything travels over HTTPS and the archive must match
  its SHA-256 in `checksums.txt`. When `cosign` is in the `PATH`, that file
  must also be signed by `release.yml` running on that very tag; a failure
  aborts. Embedding sigstore-go was rejected for the dependencies it adds.
- **Replacement.** The new binary is written next to the old one and renamed
  over it, so an error leaves the old one in place. Windows cannot overwrite
  a running executable: it is renamed to `.exe.old`, which the next update
  removes.

## Consequences

- Without cosign, the checksum detects a corrupt download but not a tampered
  release; the command says the signature was not checked.
- Asset names, `checksums.txt` and the path of the release workflow are now
  relied upon by published versions: changing them breaks their updates.
- Man pages and completions extracted by hand are not updated.
- A plugin tool called `update` is hidden by the command in the CLI.
