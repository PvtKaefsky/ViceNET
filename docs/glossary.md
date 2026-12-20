# Glossary

| Term | Context | Definition | Code name | Avoid |
| --- | --- | --- | --- | --- |
| Upstream | fork | The repository `trevaun23/ViceNET`, branch `main`, reached through the git remote `upstream`. | `upstream/main` | origin, parent |
| Upstream-owned file | fork | A path that exists on `upstream/main`, changed by the fork only where no seam can do the job. | `docs/fork.md` table | core file |
| Fork-owned file | fork | A path that does not exist on `upstream/main`, such as `companion/fork_<name>.go`. | `fork_` prefix | custom file |
| Sync | fork | A merge of `upstream/main` into the fork's `main` through GitHub's **Sync fork** button, or through a pull request where GitHub reports a conflict. | none | rebase, update |
| VISE | game | The plugin loader of the VIctory-based GTA VI build that loads `ViceNet.asi`. | none | |
| In-game plugin | game | The freestanding C++ DLL `ViceNet.asi` that reads the world through game natives and runs actions in the game. | `plugin/src/vicenet.cpp` | mod, ASI |
| Companion | companion | The Go program `ViceNet.exe` that holds NPC dialogue, memory, voices, actions, triggers and the dashboard. | `companion/`, `package main` | server, backend |
| Game link | companion | The JSON-lines connection between the in-game plugin and the companion, on `\\.\pipe\ViceNet` under Windows and TCP `127.0.0.1:18095` elsewhere. | `runGameLink` | socket |
| Dashboard | companion | The web page and HTTP API the companion serves on `127.0.0.1` at the configured port or the next free one up to nine above it. | `runWeb`, `companion/web/index.html` | web UI, admin panel |
| Dashboard guard | companion | The fork's handler wrapper that refuses a foreign `Host`, and a foreign `Origin` on methods other than `GET`, `HEAD` and `OPTIONS`, with HTTP 403. | `forkWebGuard` | CORS filter, firewall |
| Install folder | companion | The folder of `ViceNet.exe`, or the one `-dir` names, holding `config.json`, `prompts`, `actions`, `triggers`, `saves`, `voices` and `logs`. | `-dir` flag | data dir |
| Provider | companion | An LLM, TTS or STT service the user configures by base URL and key. | `Provider` | backend, vendor |
| Role | companion | A named LLM use, such as `default` or `memory`, mapped to a provider and models. | `Role`, `cfg.Roles` | profile |
| Plugin | companion | A companion extension registered with the Plugin Hub, with its own settings, actions and tick. | `Plugin`, `registerPlugin` | in-game plugin, add-on |
| Plugin Hub | companion | The registry that takes a `*Plugin` from `init()` and stores its state under `cfg.Plugins[<id>]`. | `companion/pluginhub.go` | plugin manager |
| Seam | companion | A registration function that lets a new file extend the companion without editing an upstream file. | `registerPlugin`, `registerExternalDecorator`, `registerEventSchema`, `metaDefine` | hook, extension point |
| Decorator | companion | A named value a prompt template reads, defined in code or registered through the API. | `Decorator` | variable, macro |
| Action | companion | Something an NPC can do in the game, defined in code or as YAML in the install folder. | `ActionDef` | command |
| Trigger | companion | A rule that reacts to game events, defined in code or as YAML in the install folder. | `Trigger` | hook, listener |
| External mod | companion | A separate process that registers decorators, actions, triggers and events through `/api/v1`, sending no `Origin` header. | `/api/v1` | client |
| Living World | companion | RageMC's Leonida extension pack, embedded from `companion/llw/`. | `companion/livingworld.go` | |
