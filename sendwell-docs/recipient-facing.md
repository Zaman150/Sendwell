# What recipients see

A lead only ever sees the sender's own mailbox and domain. Sendwell's name never
reaches them.

| Surface | What it shows |
|---------|---------------|
| The email | Your copy, your signature and an optional opt-out line. Sent through your mailbox provider, never from the Sendwell server |
| Message headers | Standard headers plus RFC 8058 one-click unsubscribe. No product name |
| Tracked links and the open pixel | Your tracking domain. Tracked links redirect to the real address |
| Tracking service responses | `X-Tracking-Service` and `X-Tracking-Host` headers, no product name |
| Unsubscribe page | The sending workspace's name and accent only |
| UTM tags | `utm_source=sendwell` unless the campaign sets its own |

Mailbox owners also see a `Sendwell` folder (a label on Gmail) where warmup mail
is filed. A mailbox can name its own folder instead.

## The check

`internal/sendwell` runs with the normal Go tests. It parses the files that
build these surfaces and fails if any string in them says Warmbly, and it checks
the defaults above directly. If it fails after an upstream merge, run
`scripts/sendwell/rebrand.sh` or rename the new string by hand.
