# Inbox Board and Triage

The inbox has three views, switched from the List | Board | Triage control in
its header. Your choice is remembered in this browser. Scheduled and Social
always show List.

## Categories

Replies sort into six categories. They are ordinary inbox labels, so they also
show in List, filters and segments.

| Key | Category | Tagger verdict it records |
|---|---|---|
| 1 | Interested | agreed |
| 2 | Meeting | scheduling |
| 3 | Not now | not_now |
| 4 | Not interested | not_interested |
| 5 | Wrong person | wrong_person |
| 6 | Unsubscribe | opt_out |

Picking a category replaces any other category on the thread, removes the
tagger's "Needs review" label and corrects the tagger's stored verdict, so AI
drafts and reply stats follow your decision. Picking Unsubscribe records the
verdict but does not add the address to the suppression list; use the
contact's unsubscribe action for that.

## Board

One column per category plus Uncategorized. Move a reply by dragging its card,
from the small category menu on each card, or with the keyboard. A move shows
at once and is undone if the server refuses it. Clicking a card opens the
thread in a drawer. A card cannot be dropped back onto Uncategorized.

## Triage

One reply at a time, oldest first, with a decision rail beside it. Triage
shows replies that have no category yet and skips bounces, out-of-office,
auto-replies and notifications. Deciding moves to the next reply; K walks back
so you can change a decision. Enter accepts the suggested category when there
is one (Wrong person, Meeting for "wants a call", Interested for "mentions
pricing") and otherwise moves on.

## Intent chips

Rows, cards, the thread header and the Triage rail show chips read from the
tagger's answer: wants a call, mentions pricing, wrong person, uses a
competitor. They appear once tagging has run on a reply.

## Keyboard shortcuts

| Key | List | Board | Triage |
|---|---|---|---|
| J / K | Move | Move within a column | Next / previous reply |
| H / L | | Previous / next column | |
| Enter | Open | Open the focused card | Accept the suggestion or go to the next reply |
| S | Star the open thread | Star the focused card | Star |
| T | Category menu | Category menu on the focused card | Category menu |
| 1 to 6 | | Set the focused card's category | Decide |
| E | Archive | Archive the focused card | Archive and go to the next reply |
| Escape | | Close the drawer, else clear focus | |

E and X keep their existing meanings (archive and select), which is why the
category menu is T and stars are S. Press `?` for the full list.

## API

| Endpoint | What it does |
|---|---|
| `GET /v1/unibox/triage/categories` | The six categories |
| `POST /v1/unibox/triage/insights` | Intent chips for up to 200 threads |
| `PUT /v1/unibox/thread/category` | Set a thread's category |
| `POST /v1/unibox/thread/star` | Star or unstar a thread |

All four need inbox access. Category and star changes are written to the audit
log, so teammates see them live.
