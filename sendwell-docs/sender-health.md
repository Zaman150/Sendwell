# Sender health

Each mailbox's sender health is its inbox rate over the last 7 days at Google,
Microsoft and Yahoo, measured on verified warmup deliveries. It is the score
the mailbox cards and the dashboard already show; Sendwell keeps one score and
refreshes it every hour.

| Score | Shown as |
|-------|----------|
| Fewer than 20 measured emails | Building data |
| 90 to 100 | Green |
| 70 to 89 | Amber |
| Below 70 | Red |

## Alerts

When a mailbox's score is below 70 after falling 10 or more points from its
best in the last 7 days, members who manage mailboxes get an alert by email
and Slack (the "Placement alerts" notification, on by default). It fires once;
it can fire again after the score is back at 70 or more.

Snapshots are kept 8 days (`sender_health_history`) and rebuilt on another
instance, so they are not part of a workspace export.
