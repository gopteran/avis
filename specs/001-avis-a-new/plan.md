# Implementation Plan: Avis – Discord Management Bot

**Branch**: `001-avis-a-new` | **Date**: September 12, 2025 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `/specs/001-avis-a-new/spec.md`

## Execution Flow (/plan command scope)

```txt
1. Load feature spec from Input path
   → If not found: ERROR "No feature spec at {path}"
2. Fill Technical Context (scan for NEEDS CLARIFICATION)
   → Detect Project Type from context (web=frontend+backend, mobile=app+api)
   → Set Structure Decision based on project type
3. Evaluate Constitution Check section below
   → If violations exist: Document in Complexity Tracking
   → If no justification possible: ERROR "Simplify approach first"
   → Update Progress Tracking: Initial Constitution Check
4. Execute Phase 0 → research.md
   → If NEEDS CLARIFICATION remain: ERROR "Resolve unknowns"
5. Execute Phase 1 → contracts, data-model.md, quickstart.md, agent-specific template file
6. Re-evaluate Constitution Check section
   → If new violations: Refactor design, return to Phase 1
   → Update Progress Tracking: Post-Design Constitution Check
7. Plan Phase 2 → Describe task generation approach (DO NOT create tasks.md)
8. STOP - Ready for /tasks command
```

## Summary

Avis is a Discord management bot for the Gopteran ecosystem, built in Go. It automates moderation, manages roles, supports multi-server operation, sends welcome messages, logs actions, and securely handles tokens and API rate limits. The technical approach will leverage Go libraries for Discord integration, concurrency, and secure configuration.

## Technical Context

**Language/Version**: Go 1.24+
**Primary Dependencies**: DiscordGo (github.com/bwmarrin/discordgo), logrus, viper
**Storage**: Configuration files (YAML/JSON), in-memory for runtime state
**Testing**: Go test, testcontainers for integration
**Target Platform**: Linux/Windows server
**Project Type**: Single (CLI bot)
**Performance Goals**: Respond to commands within 2 seconds, handle 1000+ concurrent users
**Constraints**: Must handle Discord API rate limits, secure token storage, auto-reconnect
**Scale/Scope**: Support 10+ servers, 10k+ users per server

## Constitution Check

**Simplicity**:

- Projects: 1 (bot)
- Using framework directly? Yes (DiscordGo)
- Single data model? Yes
- Avoiding patterns? Yes (no unnecessary abstractions)

**Architecture**:

- EVERY feature as library? Yes (modular bot features)
- Libraries listed: DiscordGo (Discord API), logrus (logging), viper (config)
- CLI per library: Bot exposes CLI for config and diagnostics
- Library docs: Planned in llms.txt format

**Testing (NON-NEGOTIABLE)**:

- Unit tests for command handlers, moderation logic
- Integration tests for Discord API interactions
- Red-Green-Refactor cycle enforced

---

## Progress Tracking

- [x] Initial Constitution Check
- [ ] Phase 0: research.md
- [ ] Phase 1: contracts/, data-model.md, quickstart.md
- [ ] Post-Design Constitution Check
- [ ] Phase 2: Task generation approach described

---

## Phase 0: Research

Research will cover Discord API capabilities, Go libraries for Discord, best practices for bot security, rate limit handling, and multi-server management. Artifact: research.md

## Phase 1: Design

Artifacts:

- contracts/: Define bot command contracts and moderation rule schemas
- data-model.md: Document entities (Server, User, ModerationRule, Command)
- quickstart.md: Setup and run instructions for developers

## Phase 2: Task Generation Approach

Tasks will be generated to implement each functional requirement, set up configuration, write tests, and document usage. Task breakdown will follow the modular structure outlined in the design phase.

---
