# Warmup pool minimum and new mailbox schedule

Sendwell paces a new mailbox in two ways. Every new mailbox follows a fixed
campaign schedule from the day it is connected. Warmup only starts new
conversations once the warmup pool is big and varied enough to be worth
warming in.

Neither guarantees inbox placement. They keep volume low while a mailbox has
no history, and they keep a small pool from writing to itself.

## New mailbox schedule

From the day a mailbox is connected, its campaign emails a day are capped by
a schedule. The default:

| Week | Campaign emails a day |
|---|---|
| 1 | 5 |
| 2 | 10 |
| 3 | 20 |
| 4 | 30 |
| After that | The mailbox's own daily cap |

- It applies to every campaign, including one set to send at full volume, and
  whether or not the mailbox warms. A campaign's own limit or ramp can still
  hold it lower.
- A bounce, a spam complaint or a warmup spam placement at Google, Microsoft or
  Yahoo pauses the climb for 3 days.
- The cap is never above the mailbox's own daily cap.
- A mailbox that warmed may also be held by the warmup graduation ceiling. The
  lower of the two applies.
- The mailbox drawer shows today's cap and the clean days left. The campaign
  send plan names it as "New mailbox schedule", and campaign estimates count
  it day by day.

The schedule starts from when the mailbox was added to Sendwell, not from the
mailbox's real age. An address you have used for years still starts at 5 a
day. If that is too slow for your setup, change the schedule or switch it off.

## Warmup pool minimum

On a self-hosted instance every workspace warms in the same pool, so the pool
is every warming mailbox across your clients. Warmup holds new conversations
until that pool has all of the following (the defaults):

- 30 mailboxes that can receive warmup mail
- 3 workspaces
- 5 sending domains
- at least one Google mailbox and one Microsoft mailbox

While the pool is below that:

- No new warmup conversation starts. A mailbox asks again every one to two
  hours. Replies to conversations already running still go out.
- The warmup ramp does not advance. When the pool first meets the minimum, every
  mailbox's warmup volume counts from that day, so nobody jumps straight to the
  volume they would have reached.
- The mailbox drawer says "Waiting for the warmup pool (12 of 30 mailboxes)" and
  lists what is still missing.
- Campaigns are not held by the pool. They follow the new mailbox schedule.

Once a pool has met the minimum, the date it opened is kept even if it later
drops below. Warmup stops new conversations again while it is below, but ramps
keep counting from the first opening.

### Why a small pool is held

A small closed pool mostly measures how your own mailboxes treat each other.
With 20 mailboxes, each one writes to the same 19 addresses again and again, and
the engagement comes from mailboxes you control. What a small pool does well is
catch broken authentication or configuration, prove that mail arrives, and
rescue warmup mail from spam. It is a weak way to build reputation. Reputation
comes from slow volume and real replies, which is what the new mailbox schedule
enforces.

### Upgrading

On the first check after upgrading:

- A pool that already meets the minimum keeps running. Its ramps keep the
  progress they had.
- A pool below the minimum stops starting new conversations until it grows.

## Settings

Both live in the admin panel under Warmup pools, in the "Pool minimum and new
mailbox schedule" card. The card also shows each pool's makeup: mailboxes per
workspace, per domain and per provider. Changes apply within a minute.

| Setting | Default | Accepted |
|---|---|---|
| Hold warmup until the pool meets the minimum | On | On or off |
| Mailboxes | 30 | 2 to 1000 |
| Workspaces | 3 | 1 to 1000 |
| Sending domains | 5 | 1 to 1000 |
| Require Google and Microsoft | On | On or off |
| New mailbox schedule | On | On or off |
| Campaign emails a day, per step | 5, 10, 20, 30 | Up to 12 rising numbers |
| Days per step | 7 | 1 to 30 |

They are stored in the instance settings document (`new_mailbox_ramp` and
`warmup_pool_gate`) and can also be set with `PUT /admin/instance/settings`.

## API

| Endpoint | What it returns |
|---|---|
| `GET /admin/warmup/pool-gate` | Each pool's verdict, makeup and breakdown (admin, view warmup pool) |
| `GET /v1/analytics/accounts/:id` | `cold_ramp.source` is `new_mailbox` when the schedule sets the cap; `warmup_pool` is present while the mailbox waits for its pool |

A campaign send plan can name the limit `new_mailbox_ramp`, and a campaign
estimate can name it as its bottleneck.
