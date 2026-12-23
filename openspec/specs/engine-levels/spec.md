# engine-levels Specification

## Purpose

Runs `default`, `cheap`, and `strong` model instances of the active engine concurrently behind the `engine` port and `duq engine` gRPC multiplex, with isolated per-slot runtime configurations.

## Requirements

### Requirement: Concurrent engine instances across model levels

The core and `duq engine` SHALL instantiate one `engine.Engine` per level defined in `internal/models/models.json` (`default`, `cheap`, `strong`) for the configured `DUQ_ENGINE`, sharing its single credential. Calls to different levels SHALL execute concurrently without blocking one another, while calls to the same `engine.Engine` instance SHALL remain serialized.

#### Scenario: Pipeline: Default and cheap levels execute concurrently over EngineService
- **GIVEN** `remote.NewLevelsServer` wrapping `default` and `cheap` engine doubles where `default` blocks on a gate channel
- **WHEN** a `Step` on `default` is in flight and a `Step` on `cheap` is invoked
- **THEN** `cheap` completes and returns its `Reply` before `default` is unblocked

#### Scenario: Pipeline: Empty level in RunStart selects default
- **GIVEN** `remote.NewLevelsServer` with `default` and `cheap` engines
- **WHEN** a `RunStart` arrives with `level=""`
- **THEN** the server dispatches the step to the `default` engine

#### Scenario: Pipeline: Unknown level in RunStart fails with InvalidArgument
- **GIVEN** `remote.NewLevelsServer`
- **WHEN** a `RunStart` arrives with `level="unknown"`
- **THEN** the stream fails with gRPC `InvalidArgument` naming `"unknown"`

### Requirement: Per-slot runtime isolation without config file races

Runtime engine adapters (`antigravity` and `claude`) SHALL isolate per-slot configuration files using `Config.Slot` (`""` for `default`, `"cheap"` / `"strong"` for non-default levels) and atomic writes (`atomicfile.Write`) so concurrent calls across slots never overwrite each other's agent or MCP config files.

#### Scenario: Pipeline: Antigravity uses distinct agent files per slot
- **GIVEN** `antigravity` adapters configured with `Slot=""` and `Slot="cheap"`
- **WHEN** both execute a `Step` concurrently
- **THEN** they write and pass `--agent duq` and `--agent duq-cheap` respectively without overwriting each other

#### Scenario: Pipeline: Claude uses distinct MCP config files per slot
- **GIVEN** `claude` adapters configured with `Slot=""` and `Slot="cheap"` with tools offered
- **WHEN** both execute a `Step` concurrently
- **THEN** they write `mcp.json` and `mcp-cheap.json` respectively and pass the matching `--mcp-config` path

### Requirement: Per-level context fit checks

`cmd/duq` SHALL validate `models.json` and construct `Fits[level]` for every level (`default`, `cheap`, `strong`) of `DUQ_ENGINE` at startup so any internal caller on `cheap` or `strong` checks request size against that level's own model window.

#### Scenario: Pipeline: Core startup validates windows for all levels of native engine
- **GIVEN** `DUQ_ENGINE=native` and a `models.json` entry whose `cheap` or `strong` model has no `windows` entry
- **WHEN** `coreSetup` runs
- **THEN** it fails fast naming the model and engine adapter
