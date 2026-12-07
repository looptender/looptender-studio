# How Looptender Studio works

Studio is one Go package, `github.com/looptender/looptender-studio/studio`. It renders a single screen on the server with `html/template`, embeds its templates and assets with `embed.FS`, and keeps the page current over server-sent events. It has no third-party Go dependencies.

## Mounting

The Looptender runtime imports the package and mounts the handler at `/s/<segment>/studio/`, behind its own request guard and session:

```go
mux.Handle("/s/<segment>/studio/", http.StripPrefix("/s/<segment>/studio", studio.New(backend)))
```

Studio never handles authentication, cookies or the listener. A request for `/s/<segment>/studio` without the trailing slash is redirected to `studio/`, so every URL the page uses can be relative.

## Reading: the Backend

`studio.Backend` is the interface the runtime implements in-process. Its payloads are the JSON of the core's Studio API (schema 1): `Info`, `Snapshot`, `Subscribe` (each new snapshot until the context ends), `Prepare` and `Confirm`. Studio decodes snapshots into the typed structs in `api.go` and refuses a snapshot whose `schemaVersion` it does not read; the page then shows an error line instead of guessing.

| Path under the mount | What |
| --- | --- |
| `/` | the screen |
| `/board` | the screen's content alone, for a manual refresh |
| `/events` | `event: board` frames with freshly rendered content: once at connect, after each snapshot from `Subscribe`, and every 15 seconds so ages stay current; `: keep-alive` every 25 seconds; `retry: 5000` |
| `/assets/…` | `tokens.css`, `studio.css`, `studio.js` |

Every other method than `GET` and `HEAD` is answered with `405`. Studio serves nothing that changes anything.

## Changing: straight to the core

Approve (a resume, in schema 1) goes from the browser to the core's own API at `../api/v2/`, never through a Studio route:

1. `GET ../api/v2/` for the session's form value.
2. `POST ../api/v2/loops/<key>/prepare` with `X-Keepgoing-Form` and `{"action":"resume"}`. The core answers with a review of the exact change, or a refusal.
3. The page shows the review in a dialog. Confirming sends `POST ../api/v2/loops/<key>/confirm` with the review's single-use form value.
4. The page shows the core's result text. A `review_again` result offers a fresh review.

So the core's guard sees the person's own browser request, and its person-only checks (a person's session on a panel a person started, an unchanged control record, a presence check where one applies) decide. Studio holds no form value, token or credential of its own.

## The screen

- **Tiles**: loops, working, needs you, at limit, lanes, inactive, and the fastest account burn.
- **Needs you**: each waiting loop with its reason, age and Resume button.
- **Accounts**: used percentage per window, soonest reset, burn (the highest rate across the account's windows, in points per hour), when a window runs out before its reset, how many loops share the account, and when it was read.
- **Loops**: account, route (harness and model), loop, state, burn of its account, lanes, last check and sends; lanes nested under their loop. Inactive and archived loops are one collapsed row.

Every value comes from the core. A missing reading is a dash with the core's reason in a note, never a zero. Lane rows show a dash for burn while the core reports `lanes.usage` as `not_reported`.

## Look

Tokens live in `studio/assets/tokens.css` and match the Looptender brand's Direction B ("Orbital Control") values used on the public site. Ordinary facts use neutrals and the brand blue; amber marks only what needs the person, red only what is wrong. Panels have uniform 1px borders. The theme follows the system and can be set to light or dark from the header; the choice is kept in local storage. Notes open as popovers from a small button, so they work by touch and keyboard as well as by hover.

The page has no inline script or style, so its content security policy allows only its own assets.
