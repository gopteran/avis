# Avis

## Overview

Avis is the Discord bot for the Gopteran project — a dedicated, intelligent assistant designed to facilitate communication, automate tasks, and provide seamless interactions within the community and development ecosystem.

Just as birds have long served as messengers, connecting distant places with speed and reliability, Avis bridges Gopteran’s teams and its users, delivering information, responding to commands, and keeping the environment lively and informed.

## Purpose

- Act as the official Discord interface for Gopteran, providing updates, alerts, and announcements  
- Automate routine tasks to reduce manual overhead for the community and development teams  
- Facilitate engagement, moderation, and support in the Discord server  
- Serve as a reliable bridge between the Gopteran ecosystem and its users

## Why the name "Avis"?

The name “Avis” is Latin for “bird,” embodying the qualities of communication, agility, and responsiveness:

- **Biological inspiration:**  
  Birds are natural messengers, connecting distant locations, signaling important events, and enabling rapid information flow.  

- **Architectural analogy:**  
  Similarly, Avis serves as a messenger inside Discord, delivering messages, responding to commands, and ensuring the community stays informed and coordinated.  

- **Automation & assistance:**  
  Like a bird that carries messages without tiring, Avis automates repetitive tasks, freeing teams to focus on strategic work.

## Functional role

- **Messaging & Alerts:** Sends announcements, reminders, and critical updates to the Discord community  
- **Interaction & Commands:** Responds to user queries, executes commands, and provides information on the ecosystem  
- **Moderation & Logging:** Optionally assists in maintaining server rules and logs important events for reference  
- **Integration:** Can interface with other Gopteran components to provide real-time data and operational feedback

## Design philosophy

Avis embodies speed, clarity, and responsiveness — a digital messenger that is always attentive, always ready to serve, and always in tune with the ecosystem. Its lightweight, modular design allows it to evolve alongside Gopteran while remaining unobtrusive and reliable.

---

By naming this bot “Avis,” we emphasize its role as the communicative thread within the Gopteran project — a messenger that keeps the community informed, connected, and empowered.

## Running

Avis runs as a systemd service on Linux (amd64 or arm64), without Docker. It is one static binary; it opens no ports, it only connects out to Discord.

### Discord permissions and intents

Avis uses slash commands, so it needs **no privileged intents** (no Message Content, no Server Members). It connects with the `GUILDS` intent only, which it needs to receive interactions and keep guild state.

Invite it with the `bot` and `applications.commands` scopes and these permissions:

| Permission | Why |
| --- | --- |
| Manage Roles | `/role create`, `delete`, `add`, `remove` |
| Manage Channels | `/channel create`, `delete` |

That is permission integer `268435472`. Avis can only change roles below its own highest role, so place its role accordingly. It never grants `ADMINISTRATOR`. `avis requirements` prints the exact list the running version needs; a release that needs more than the previous one is never installed automatically (see below).

### Install

You need `systemd` and the files from a [release](https://github.com/gopteran/avis/releases): `avis-updater_<version>_linux_<arch>` plus the unit files in `deploy/systemd/`. The updater installs `avis` itself.

```sh
# 1. The updater (replace VERSION and ARCH, e.g. v0.1.0 and amd64).
gh release download VERSION -R gopteran/avis -p 'avis-updater_*_linux_ARCH' -p checksums.txt
sha256sum --ignore-missing -c checksums.txt
# The checksum only proves the download is intact. The attestation proves this
# repository's release workflow built the file; the updater runs as root, so check it.
gh attestation verify avis-updater_VERSION_linux_ARCH -R gopteran/avis \
  --signer-workflow gopteran/avis/.github/workflows/release.yml
sudo install -m 0755 avis-updater_VERSION_linux_ARCH /usr/local/bin/avis-updater

# 2. Units (from the repository, deploy/systemd/).
sudo install -m 0644 deploy/systemd/avis.service deploy/systemd/avis-updater.service deploy/systemd/avis-updater.timer /etc/systemd/system/

# 3. Configuration and the token. The token file is only readable by root;
#    systemd hands it to the service as a credential.
sudo install -d -m 0755 /etc/avis /opt/avis
sudo install -m 0644 configs/config.yaml /etc/avis/config.yaml   # set guilds: in it
sudo sh -c 'umask 077; cat > /etc/avis/discord_token'             # paste the token, Ctrl-D

# 4. Install avis (verifies checksum and attestation), then start everything.
sudo avis-updater -version VERSION
sudo systemctl daemon-reload
sudo systemctl enable --now avis.service avis-updater.timer
```

`journalctl -u avis` shows the bot, `journalctl -u avis-updater` the updater. `avis version` prints the version and commit.

The service runs as a dynamic unprivileged user with its own state directory (`/var/lib/avis`) and the usual systemd sandboxing. The token is passed with `LoadCredential=` and `AVIS_BOT_TOKEN_FILE`; it is not in the unit, the environment, the log or the repository. The service is `Type=notify`: avis reports ready once it is connected to Discord and feeds a 60 second watchdog while the connection is healthy. A lost connection is waited out for five minutes (the client reconnects by itself) before systemd restarts avis, and a crash restarts it after 15 seconds, at most 5 times in 10 minutes. Stopping avis closes the Discord connection first.

### Updates

`avis` cannot replace its own file. The separate `avis-updater` does it, started every hour by `avis-updater.timer`. It only looks at published releases of this repository and for each one it:

1. downloads the files and checks the SHA-256 against `checksums.txt`;
2. checks the GitHub build attestation: the file must have been built by `.github/workflows/release.yml` of `gopteran/avis` at that release tag;
3. keeps the old version, switches `/opt/avis/current` to the new one, restarts the service and waits until it is ready and stays up;
4. otherwise switches back to the previous version, restarts, and never tries the failed version again.

Restarting stops the old process before the new one starts, so two never run with the same token. Every update and rollback is logged in the journal.

Patch and minor versions are installed automatically once they are old enough. A **new major version**, or a release that needs **more Discord permissions or an extra intent** than the installed one, is left alone: the updater logs `update is waiting for approval` and the release notes start with **Needs manual approval**. Change the bot's permissions in Discord first, then install it yourself:

```sh
sudo avis-updater -version v0.2.0
```

Settings go in `/etc/avis/updater.env` (see `deploy/updater.env.example`), no restart needed:

| Variable | Meaning |
| --- | --- |
| `AVIS_UPDATE_ENABLED` | `false` turns automatic updates off (default `true`). |
| `AVIS_UPDATE_VERSION` | Stay on exactly this version, e.g. `v0.1.0`. |
| `AVIS_UPDATE_MIN_AGE` | Wait this long after a release (default `24h`). |

Going back by hand: `sudo avis-updater -version v0.1.0` installs that release (checked like any other) and restarts. To stop it moving forward again, also set `AVIS_UPDATE_VERSION` or turn updates off. Without the updater you can also point `/opt/avis/current` at another directory in `/opt/avis/versions/` and run `systemctl restart avis`. The updater itself is not updated automatically; install a new `avis-updater` the same way as in step 1.

### Running it yourself

Not using the updater: `mage build`, put the binary anywhere and run `avis`; you only need the unit and the credential. Configuration is `configs/config.yaml` plus environment.

| Variable | Meaning |
| --- | --- |
| `AVIS_BOT_TOKEN` or `AVIS_BOT_TOKEN_FILE` | Bot token, or a file holding it. Never in the YAML file. |
| `AVIS_GUILDS` | Comma separated server IDs avis may act in (or `guilds:` in the YAML). Other servers are refused. |
| `AVIS_CONFIG` | Path of the config file, default `configs/config.yaml`. |
| `AVIS_LOG_LEVEL`, `AVIS_LOG_FORMAT` | `debug`/`info`/`warn`/`error`, `text`/`json`. |

Run one instance only; two would both answer every command.

### Releasing

Tag a commit on `main` with `vMAJOR.MINOR.PATCH` (below 1.0 for now, starting at `v0.0.1`). `.github/workflows/release.yml` runs `mage check`, builds both programs for linux amd64 and arm64 with `CGO_ENABLED=0`, and publishes the release with `checksums.txt`, `requirements.json` and a GitHub attestation for each `avis` file and for `requirements.json`.

## Data

avis keeps its state in one SQLite file, `avis.db`, in the data directory (`data_dir`, `AVIS_DATA_DIR`, else `$STATE_DIRECTORY`, else `./data`). The driver is pure Go, the database runs in WAL mode and is migrated with the numbered files in `internal/store/migrations`. It holds the IDs of what avis manages, who may hold a protected role, per-server settings and the change log. Commands that change something are written to the change log with who ran them; entries older than `log_retention_days` (default 90, 0 keeps everything) are removed after each backup.

- A backup is made once a day with SQLite's own `VACUUM INTO`, into `backup.dir` (default `<data_dir>/backups`); the newest `backup.keep` (default 7) files are kept. `avis backup` makes one now.
- `avis export` prints the database as JSON.
- A new or empty database is not approved: avis then changes nothing on the server, and commands answer that the owner has to approve first. The owner runs `avis approve` on the host to allow it.
- `approve`, `backup` and `export` never create a database. If `avis.db` is not in the chosen data directory they fail and name that directory; only the service creates the file.

### Operator commands on the service host

The service runs as a dynamic user with `StateDirectory=avis`, so the database is `/var/lib/private/avis/avis.db` (`/var/lib/avis` is a symlink to it), and `$STATE_DIRECTORY` is only set inside the unit. Do not run `avis approve` from a plain shell, and not as root against that directory: root-owned WAL/SHM files would stop the service from opening the database. Use `deploy/avisctl`, which starts the command with `systemd-run` as the same dynamic user and state directory:

```sh
sudo install -m 0755 deploy/avisctl /usr/local/sbin/avisctl
sudo avisctl approve
sudo avisctl backup
sudo avisctl export > avis-export.json
```

The service must have been started once, so that `avis.db` exists. `avisctl` reads `/etc/avis/config.yaml` (override with `AVIS_CONFIG`); leave `data_dir` out of it, the state directory is picked up by itself. The `systemd-run` call has not been tried on a real host yet; what is tested is that the commands fail without creating a file.

Not built yet: reading the server in after a fresh start, copies of the server, the Git file, and the Discord audit log feed (`GUILD_MODERATION`, needs View Audit Log).

## Commands and permissions

`/role create|delete|add|remove|list` and `/channel create|delete|list`. Besides the default permissions Discord applies to a slash command (which server admins can change), every command checks the caller in code:

- the caller needs Manage Roles or Manage Channels (or owns the server);
- nobody can create or give a role with permissions they lack themselves, or a role at or above their own highest role, or change a member who is not below them;
- `ADMINISTRATOR` can never be granted through a command, not even by the owner;
- when something cannot be checked, the command is refused.

Every command is logged with who did what and the outcome.

## Development

All tasks go through [mage](https://magefile.org): `mage setup`, `mage check` (what CI runs), `mage test`, `mage lint`, `mage fmt`, `mage build`, `mage release` (needs `RELEASE_TAG`).
