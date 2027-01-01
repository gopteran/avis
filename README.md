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

Avis uses slash commands, so it needs no privileged intents (no Message Content, no Server Members). Invite it with the `applications.commands` and `bot` scopes.

Configuration: `configs/config.yaml` plus environment.

| Variable | Meaning |
| --- | --- |
| `AVIS_BOT_TOKEN` or `AVIS_BOT_TOKEN_FILE` | Bot token, or a file holding it (Docker secret). Never in the YAML file. |
| `AVIS_GUILDS` | Comma separated server IDs avis may act in (or `guilds:` in the YAML). Other servers are refused. |
| `AVIS_CONFIG` | Path of the config file, default `configs/config.yaml`. |
| `AVIS_LOG_LEVEL`, `AVIS_LOG_FORMAT` | `debug`/`info`/`warn`/`error`, `text`/`json`. |

Run one instance only; two would both answer every command.

## Commands and permissions

`/role create|delete|add|remove|list` and `/channel create|delete|list`. Besides the default permissions Discord applies to a slash command (which server admins can change), every command checks the caller in code:

- the caller needs Manage Roles or Manage Channels (or owns the server);
- nobody can create or give a role with permissions they lack themselves, or a role at or above their own highest role, or change a member who is not below them;
- `ADMINISTRATOR` can never be granted through a command, not even by the owner;
- when something cannot be checked, the command is refused.

Every command is logged with who did what and the outcome.

## Development

All tasks go through [mage](https://magefile.org): `mage setup`, `mage check` (what CI runs), `mage test`, `mage lint`, `mage fmt`, `mage build`, `mage docker`.
