# System Prefixes (ViceNet 2.5.5)

System Prefixes are your own standing instructions for the AI. You write them once, and ViceNet adds them to the system message of every AI request they apply to. You don't need to edit any prompt template.

## Where to find it

Dashboard → **Prompts** → **System Prefixes**, at the top of the page.

- **System Prefixes on**: the whole system on or off.
- **Enforce vocabulary rules on what the AI wrote**: checks banned words in the AI's actual output, not just in the instructions it's given.
- **Token budget** (default 1,500): you get a warning when the instructions that apply to a request go over it. Nothing is ever cut.

Your prefixes are stored in `plugins\ViceNet\system_prefixes.json`. That's an application setting, not part of any save chain. It is never anyone's memory, and updates never overwrite it. Changes apply on the next AI request, with no restart.

## Creating a prefix

Click **+ New prefix** and fill in:

- **Name / Description**: for you.
- **Type**:
  - **Plain instructions**: used exactly as written.
  - **Jinja template**: a file in `prompts\prefixes\<name>.prompt`, rendered with `npc.name`, `npc.is_companion`, `npc.groups`, `task`, `role` and `player.name`. A template is only used when a prefix selects it. Being in the folder doesn't turn it on.
- **Instructions**: any natural-language text.
- **Priority**: higher priorities come first. You can also use ▲ ▼ to reorder.
- **AI tasks**:
  - Leave this empty and the prefix applies to everything people say or write: dialogue, companion and ambient talk, Game Master scenes, Agency lines, texts, group chats, reactions, thoughts, diaries and narration.
  - Tasks with a fixed answer format only get a prefix that names them. These are action evaluation, Game Master planning, Agency decisions, memory, bios, experience appraisal and learning, mod prompts, and translation. When such a task gets a prefix, it also gets a reminder to keep its format.
- **People (UUIDs)**: only these people. Use the UUID from their NPC page URL; several UUIDs mean any of them.
- **Groups**: `companion`, `persistent`, `ambient`, `police`, `gang`, `male`, `female`, or a relationship group.
- **Companions only**: only people who are your companions right now.

Every selector you set must match. Within one selector, several values are alternatives. A prefix aimed at one person is never applied to a scene or request that isn't about that person.

### Examples you can copy

- "NPCs should speak more casually and avoid overly poetic language." (no tasks selected)
- "NPCs should not constantly agree with the player." (no tasks selected)
- "Companions should develop familiarity with the player's behavior through their shared experiences." (Companions only)
- "Never refer to Florida as Florida. Use Leonida." Add a vocabulary rule: Florida → Leonida (replace).

## Presets

The built-in presets are listed and switched off. Tick one to use it, and edit it as you like:

- Natural Human Dialogue
- Lived Experience and Personal Development
- Independent NPC Personality
- Companion Familiarity
- Emotional Continuity
- Leonida World Consistency
- Reduced Repetitive Dialogue
- Personal Opinions and Social Boundaries
- Realistic Conversational Length
- Reduced Player-Centric Behavior
- Independent NPC Motivations
- Contextual Memory Recall
- Long-Term Personality Development
- Natural Social Boundaries
- Custom Vocabulary Restrictions
- Reduced Artificial Politeness

## Vocabulary rules (banned words and phrases)

Add rules in a prefix with **+ word or phrase**. Each rule has:

- **Match**: `whole_word` (the default), `phrase` (several words) or `substring`. Matching is case-insensitive unless you tick **case**. It handles curly or straight apostrophes, hyphens and extra spaces.
- **Enforcement**:
  - `replace`: swapped for the replacement, keeping capitals ("Miami" → "Vice City").
  - `regenerate`: in conversation, the line is asked for again within the same turn and its time and attempt budget. The new reply replaces the old one completely, including its action and thought. Where a line can't be asked for again, the sentence is left out.
  - `block`: the sentence is left out. If nothing is left, nothing is said.
  - `prompt_only`: the AI is only told about it.

Rules are checked on the final text: after every other change to a line, and before it's spoken, subtitled, texted or remembered. A line that's dropped never becomes a memory, never changes a relationship, and never counts as an experience. Only words people say or write are changed. JSON fields, action names, IDs, world records, what you type and the game's own lines are never touched. A rule that would loop (A → B → A), or that contains its own term in the replacement, is refused when you save.

## How prefixes relate to personality and memory

Prefixes shape how the AI expresses and interprets things. They never change what happened, and they never make anyone remember something that didn't happen.

- What people really lived through comes from the Living Experience system. A prefix can't add experiences, raise their importance, change traits or relationships, or rewrite anyone's history.
- Changing a prefix never changes anyone's past.

## Seeing what applies

- **Effective system prompt**: pick a task and a person, then click **Preview**. You see:
  - which prefixes apply, in order, with their rendered text;
  - which were left out and why;
  - the vocabulary rules;
  - the final message composition.

  The preview makes no AI request.
- **AI Requests**: each request shows its task and the System Prefixes applied (with their revision and an estimated token count). It also lists any that were left out and template errors. The request shown there is exactly the one that was sent.

## Import and export

**Export** downloads your prefixes. **Import** takes such a file, in one of two modes:

- **Merge**: a prefix with the same id is replaced and new ones are added.
- **Replace**: your list becomes the imported one.

Every prefix is checked first; if any one is invalid, nothing changes.

## API

These endpoints are for the dashboard only (mods have no write access):

- `GET /api/fw/prefixes`
- `POST /api/fw/prefixes`
- `PUT /api/fw/prefixes/{id}`
- `DELETE /api/fw/prefixes/{id}`
- `POST /api/fw/prefixes/reorder` with `{"ids":[...]}`
- `POST /api/fw/prefixes/preview` with `{"task","npc","role"}`
- `GET /api/fw/prefixes/export`
- `POST /api/fw/prefixes/import` with `{"mode":"merge|replace","data":{...}}`
- `POST /api/fw/prefixes/reload`
