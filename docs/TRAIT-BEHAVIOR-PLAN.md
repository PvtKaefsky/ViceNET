# ViceNet trait behavior plan

Treat each slider as a signed input from −100 to +100. Zero leaves the baseline alone. The positive and negative columns map the two ends of every trait in `companion/traits.go`. Use the effective values from `traitsOf`, including manual overrides. The behaviors below are proposed, except for the existing trait-driven passenger reactions and group preferences.

## How to apply the traits

1. Preserve factual state, consent, relationships, obligations, game safety, and native action eligibility first. A trait can prefer an eligible action, change how an NPC performs it, influence what they notice or remember, or make silence the preferred response.
2. Give each event only the relevant traits. Normalize each score to −1…+1 and cap the combined adjustment. Make the primary trait stronger than supporting traits. Use a stable per-event variation so a regular NPC stays recognizable and still reacts differently as relationships and circumstances change. Keep separate cooldowns for action, speech, and escalation.
3. Compute the appraisal before generating an NPC line. Provide the resulting behavior and known facts to the dialogue and phone prompts. Record the chosen behavior, eligible alternatives, contributing traits, and observed outcome in diagnostics. An action can fail in the game and must receive confirmation before dialogue or memory treats it as done.
4. Build the decision functions in `companion/traits.go` and dedicated policy files by domain. Call them from the existing entry points below. Reserve authored lines and critical scripted events for their existing rules.

## Risk, crime and driving

| Trait | Positive end | Negative end | Code entry points |
|---|---|---|---|
| Reckless Driver | Enjoys steady speed and drifting, brushes off minor bumps | Warns sooner, asks to slow down, leaves the ride when possible | `ridetraits.go`, `gamemood.go` |
| Crime-Loving | More willing to join a known player's illicit proposal or stay quiet about it | Declines, distances themselves, or reports what they witnessed if appropriate | existing witness/report path, `offer_context.go` |
| Thrill-Seeker | Volunteers for eligible high-excitement outings and reacts positively to speed without collision | Prefers safe routes and low-risk activities, opts out earlier | `ridetraits.go`, `hangout_world.go` |
| Aggressive | More likely to confront or retaliate when genuinely threatened | Prefers leaving or de-escalating the same threat | `combatstate.go`, `dialogue.go` |
| Rebellious | Questions authority and pushes back on demands | Cooperates with clear, lawful authority | `dialogue.go`, police and business dialogue actions |
| Materialistic | Notices valuable possessions, prizes rewards and prestige purchases | Values practical or personal outcomes | `offer_context.go`, `hangout_world.go`, item reaction handlers |
| Vengeful | Carries a witnessed grievance longer and may bring it up again | Accepts an appropriate apology sooner and lets the grievance fade | `relations.go`, `memory.go` |
| Mischievous | Suggests playful detours and harmless pranks when welcome | Sticks to the plan, ignores opportunities to prank | `hangout.go`, `dialogue.go` |
| Dishonest | Evades or knowingly bluffs about their own intent where allowed | Answers directly or explicitly declines to answer | `dialogue.go`, `phone.go` |
| Corruptible | More receptive to an eligible, explicit bribe when it fits their role | Refuses and reacts on principle | `actions.go`, business and official encounter handlers |

## Social behavior

| Trait | Positive end | Negative end | Code entry points |
|---|---|---|---|
| Extroverted | Initiates group plans and offers introductions | Prefers known people, smaller groups, or a one-on-one | `social_intent.go`, `hangout.go` |
| Talkative | More spontaneous lines and natural follow-ups | Shorter answers and longer intervals between unsolicited lines | `turns.go`, `dialogue.go` |
| Friendly | Warmer first contact and offers low-cost help | Curt introductions and fewer optional favors | `dialogue.go`, `offer_context.go` |
| Trusting | Accepts ordinary requests with fewer checks once there is enough evidence | Asks for details or reassurance before committing | `offer_context.go`, `relprogress.go` |
| Judgmental | Comments on observed conduct that conflicts with their values | Gives other people more latitude and comments less | `dialogue.go`, `memory.go` |
| Respectful | Respects turn-taking and declines courteously | Pushes in more readily and declines bluntly | `turns.go`, `dialogue.go` |
| Humorous | Jokes after a minor mishap or with receptive company | Keeps the same response direct and serious | `dialogue.go`, `ridetraits.go` |
| Attention-Seeking | Volunteers to host or tell a story when they have the floor | Lets others lead and rarely seeks an audience | `hangout.go`, `dialogue.go` speaker selection |
| Confrontational | Raises grievances openly and asks for an answer | Changes topic, postpones the discussion, or leaves it | `dialogue.go`, `convintent.go` |
| Dominant | Proposes a concrete choice and takes charge when invited | Asks the other person to choose | `hangout.go`, `dialogue.go` |
| Proper | Favors courteous, formal language and etiquette | Uses a more casual or crude register | `dialogue.go`, `phone.go` |
| Social-Media-Obsessed | Uses an eligible phone action or comments on witnessed public events | Checks the phone less and brings up social media less | `phone.go`, `schedule.go` |

## Emotional and romantic behavior

| Trait | Positive end | Negative end | Code entry points |
|---|---|---|---|
| Romantic | Prefers thoughtful dates and gestures with an established interest | Chooses casual ways of spending time and fewer romantic flourishes | `hangout_world.go`, `hearts_romance.go` |
| Faithful | Honors agreed exclusivity and declines outside flirtation | May be less committed to existing exclusivity within the game's relationship rules | `hearts_romance.go`, `dialogue.go` |
| Jealous | Asks about a witnessed romantic rival or seeks reassurance | Gives their partner more space under the same evidence | `hearts_romance.go`, `memory.go` |
| Affectionate | Shows care through words, check-ins, or consensual gestures | Expresses care through practical help or less frequent contact | `phone.go`, `dialogue.go`, gesture actions |
| Commitment-Oriented | Discusses plans and labels when the relationship is ready | Prefers lower-stakes arrangements and avoids long commitments | `hearts_romance.go`, `relprogress.go` |
| Flirtatious | Initiates flirtation when interest, context, and boundaries allow | Rarely initiates and waits for a clear signal | `dialogue.go`, `hearts_romance.go` |
| Sexual | More open to mutually welcomed adult romantic topics | Prefers nonsexual topics and affection | `hearts_romance.go`, `dialogue.go` |
| Perverted | Uses more innuendo in appropriate adult conversation | Uses cleaner, more literal language | `dialogue.go`, `phone.go` |
| Empathetic | Notices distress and offers help or checks in later | Gives brief acknowledgment and offers less unsolicited help | `gamemood.go`, `phone.go`, `memory.go` |
| Sensitive | Remembers criticism more strongly and seeks repair | Lets minor slights pass, retaining major events | `relprogress.go`, `memory.go` |
| Hot-Tempered | Escalates irritation sooner after repeated provocations | Takes longer to get angry and settles sooner | `gamemood.go`, `moodtriggers.go` |
| Patient | Waits longer before an eligible reminder, counteroffer, or cancellation | Reminds sooner and proposes moving on after delays | `hangout.go`, `convintent.go` |
| Optimistic | Suggests another option after a failed attempt | More likely to postpone or lower expectations | `hangout.go`, `dialogue.go`, `memory.go` |

## Lifestyle and daily behavior

| Trait | Positive end | Negative end | Code entry points |
|---|---|---|---|
| Spontaneous | Proposes an immediate change when priorities permit | Prefers agreed times and sticks to scheduled plans | `hangout_time.go`, `schedule.go` |
| Energetic | Chooses active errands and longer outings when rested | Prefers seated activities, shorter outings, and breaks | `schedule.go`, `hangout_world.go` |
| Clean | Notices a messy space and chooses a tidier venue or upkeep activity | Is less bothered by mess and rarely initiates cleanup | `schedule.go`, `hangout_world.go` |
| Party-Loving | Picks nightlife or a lively group when affordable and appropriate | Picks quiet places and leaves noisy events sooner | `hangout_world.go`, `hangout.go` |
| Alcohol-Loving | Chooses drinks when invited and an eligible purchase is available | Orders a nonalcoholic option or proposes a different venue | `hangout.go`, needs and purchase handlers |
| Gambling-Loving | Suggests an eligible gambling outing within a stated budget | Declines and offers another activity | `hangout_world.go`, `offer_context.go` |
| Outdoorsy | Prefers beaches, parks, and walks in suitable weather | Prefers home or sheltered venues | `hangout_world.go`, `schedule.go` |
| Foodie | Suggests distinct cuisine and remembers a meal they tried | Eats for convenience, mentions food less | `hangout_world.go`, `memory.go` |
| Fashion-Conscious | Notices verified outfits and chooses occasion-appropriate changes | Reuses outfits and comments less on clothing | `outfits.go`, `dialogue.go` |
| Adventurous | Favors new places or activities within the budget | Repeats familiar venues and routines | `hangout_world.go`, `schedule.go` |

## Work, ambition and finances

| Trait | Positive end | Negative end | Code entry points |
|---|---|---|---|
| Ambitious | Pursues career opportunities and work with a clear payoff | Prefers existing duties and fewer extra commitments | `employees.go`, `quest_intel.go` |
| Hardworking | Follows through on agreed tasks and retries reasonable failures | Takes fewer optional jobs and asks for easier terms | `employees.go`, `offer_context.go` |
| Greedy | Bargains firmly, shares less, expects a larger cut | Shares by choice within actual funds and relationships | `pocketcash.go`, `offer_context.go` |
| Frugal | Chooses lower-cost options and questions unnecessary spending | Prefers nicer options within the available budget | `playerknow.go`, `offer_context.go`, `hangout_world.go` |
| Competitive | Initiates friendly challenges and tracks outcomes | Participates for company with less focus on scores | `hangout.go`, `dialogue.go` |
| Entrepreneurial | Proposes eligible ventures and asks about ownership | Prefers predictable pay and clear terms | `quest_intel.go`, `employees.go` |
| Authoritative | Coordinates roles and gives clear instructions within actual authority | Seeks input and divides work by agreement | `employees.go`, business visit handlers |
| Perfectionist | Asks for genuine quality checks before accepting work | Accepts an adequate verified result and moves on | `quest_continuity.go`, `quest_phase23.go` |
| Status-Seeking | Values introductions and venues connected to their real aspirations | Treats people and venues more evenly across status | `hangout_world.go`, `dialogue.go` |
| Opportunistic | Takes clear, permissible opportunities for personal gain | Offers help without demanding a return when resources allow | `offer_context.go`, `quest_intel.go` |

## Delivery order and regression checks

- Start with the existing driving appraisal and add a parallel two-pole test for every trait policy as it lands. Validate catalog coverage by key so adding a trait without a policy mapping becomes visible.
- Add social decisions, hangout preferences, and offer fit next. Run identical scenes across profiles at −100, 0 and +100. Assert selected action, silence, or counteroffer before testing wording.
- Add conversation register, romance boundaries, and memory weighting. Compare trusted facts and event transcripts before and after appraisal. A trait may change the interpretation, never the recorded facts.
- Extend the same diagnostics to schedule, work, spending and reaction policies. Test competing traits and unavailable actions. Keep a bounded event log and make unsupported actions explicitly unavailable instead of inventing gameplay effects.
