# Tasks: Avis – Discord Management Bot

**Input**: Design documents from `/specs/001-avis-a-new/`
**Prerequisites**: plan.md (required), research.md, data-model.md, contracts/

---

## Phase 3.1: Setup
- [x] T001 Create Go project structure and initialize Go modules (`go.mod`, `avis.go`, `bot.go`) in repo root
- [x] T002 Initialize dependencies: DiscordGo, logrus, viper (`go get github.com/bwmarrin/discordgo github.com/sirupsen/logrus github.com/spf13/viper`)
- [x] T003 [P] Configure linting and formatting tools (e.g., `golangci-lint`, `gofmt`)

## Phase 3.2: Tests First (TDD) ⚠️ MUST COMPLETE BEFORE 3.3
- [ ] T004 [P] Write unit tests for command handlers in `avis_test.go`
- [ ] T005 [P] Write integration tests for Discord API interactions using testcontainers in `integration_test.go`
- [ ] T006 [P] Write contract tests for moderation rule logic in `moderation_test.go`
- [ ] T007 [P] Write integration test for multi-server management in `integration_test.go`
- [ ] T008 [P] Write test for secure token handling and error scenarios in `security_test.go`

## Phase 3.3: Core Implementation (ONLY after tests are failing)
- [ ] T009 Implement Server, User, ModerationRule, and Command entities in `bot.go`
- [ ] T010 Implement moderation automation logic in `bot.go`
- [ ] T011 Implement role management and assignment logic in `bot.go`
- [ ] T012 Implement welcome messaging and logging in `bot.go`
- [ ] T013 Implement multi-server support and configuration in `bot.go`
- [ ] T014 Implement secure token storage and Discord API rate limit handling in `bot.go`

## Phase 3.4: Integration & Polish
- [ ] T015 Integrate logging with logrus and configuration with viper in `bot.go`
- [ ] T016 [P] Write quickstart.md with setup and run instructions in `/specs/001-avis-a-new/quickstart.md`
- [ ] T017 [P] Document all public commands and configuration options in `/specs/001-avis-a-new/contracts/`
- [ ] T018 [P] Finalize documentation and usage examples in `/specs/001-avis-a-new/README.md`
- [ ] T019 [P] Polish code, run linting, and ensure all tests pass

---

## Parallel Execution Guidance
- Tasks marked [P] (e.g., T003, T004–T008, T016–T019) can be executed in parallel as they affect different files or are independent.
- All setup tasks (T001–T003) must be completed before starting tests or implementation.
- All tests (T004–T008) must be written and must fail before implementation (TDD).
- Core implementation tasks (T009–T014) are sequential and depend on models and tests.
- Integration and polish tasks (T015–T019) can be parallelized after core implementation.
