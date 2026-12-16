# ADR-0006: Accounts, sign-in and sessions

- Status: proposed
- Date: 2026-12-16

## Context

Phase 4 covers quality, observability and security. Accounts come first:
today anyone who can reach the API can read and change everything, so
nothing can be deployed (Phase 5) before this.

What we have today:

- Every request acts as `DevOwnerID`, a fixed id the handlers pass to the
  service. The service already takes an `ownerId` on every call and loads
  projects by it, so another owner's project is a `404`. Projects and
  history entries store `ownerId`, and entries an `actorId` (ADR-0003,
  ADR-0004).
- The browser calls REST through a rewrite on the web app's origin
  (`/api/*`). The API is planned on another host (Render) than the web
  app (Vercel), possibly with more than one instance.
- The WebSocket goes straight to the API's origin, where cookies of the
  web origin do not arrive. ADR-0004 planned a short-lived ticket for it.
- Pages are static shells. All data is read in the browser.
- `docker compose up` gives a working app with no configuration. That
  should stay true.

Out of scope: sharing a project between users, roles, and API tokens for
scripts. Solosprint is for a team of one, so an account owns its projects
and nobody else sees them. Rate limits, security headers and
observability get their own ADR.

## Decision

### Sign in with GitHub, no passwords

Users sign in with GitHub, through the OAuth authorization code flow. An
account is created on the first sign-in.

We considered:

- **Email and password.** It needs password hashing, email verification
  and a reset flow, so also an email provider, and protection against
  guessing and reused passwords. That is the most code and the most risk
  for the least gain here.
- **Magic links.** No passwords, but every sign-in then depends on an
  email provider and on the message arriving.
- **Passkeys.** A good fit for the threat model, but a lost passkey needs
  a recovery path, which brings email back.
- **A hosted identity service** (Auth0, Clerk). Less code, at the price of
  a third party holding the accounts and one more service to run locally.

The people likely to try Solosprint have a GitHub account. Those who do
not are left out for now; a second provider, such as Google, can be added
to the same flow without changing the data model.

We ask GitHub for **no scopes**, only the public profile. The access token
is used once, to read the profile, and then dropped. We store neither the
token nor an email address.

### `users`

```json
{
  "_id": "ObjectId",
  "identities": [{ "provider": "github", "subject": "583231" }],
  "name": "Mona",
  "avatarUrl": "https://…",
  "createdAt": "ISODate",
  "updatedAt": "ISODate"
}
```

- **The account is our own id**, the one `ownerId` and `actorId` hold.
  `identities` says who can sign in to it.
- **`subject` is GitHub's numeric user id**, not the login. A login can be
  renamed and then taken by someone else, who would get the account.
- **Name and avatar** are refreshed at each sign-in. `name` falls back to
  the login for people without one.
- A unique index on `{ "identities.provider": 1, "identities.subject": 1 }`
  keeps two first sign-ins at the same moment from making two accounts.
  The second one fails, and reads the account the first one made.

### Who can sign up is an explicit setting

`AUTH_GITHUB_ALLOWED_IDS` lists the GitHub user ids that may sign in, or
is `*` for anyone. The API refuses to start when GitHub sign-in is
configured without it, so a deployment cannot be open by omission.

Production starts with a list. Opening it to anyone waits for rate limits
and for a way to delete an account and its data.

### The sign-in flow

The API runs the flow. The browser only follows redirects, all on the web
app's origin, so the cookies it gets belong to that origin:

1. `GET /api/auth/github/start?next=/projects/…` makes a random `state`
   and a PKCE verifier, puts both in an `HttpOnly` cookie that lasts 10
   minutes, and redirects to GitHub.
2. GitHub redirects back to `GET /api/auth/github/callback`. The API
   checks `state` against the cookie, exchanges the code with the
   verifier, reads the profile, and finds or creates the user.
3. It starts a session and redirects to `next`.

- **`next` is only ever a path** on the web app. Anything else is replaced
  by `/`, so the flow cannot be used to send people to another site.
- **Failures** go to `/sign-in?error=<code>` with a fixed set of codes
  (cancelled, not allowed, failed). Details go to the log only.
- **`WEB_URL`** is a new setting with the web app's public address. The
  callback URL is built from it, never from request headers.
- The API takes `golang.org/x/oauth2` for the exchange and PKCE.

### Sessions are random tokens, stored hashed

A session token is 32 random bytes in a cookie. The database stores its
SHA-256, so a leaked backup holds nothing that can sign in:

```json
{
  "_id": "Binary (SHA-256 of the token)",
  "userId": "ObjectId",
  "createdAt": "ISODate",
  "expiresAt": "ISODate"
}
```

We considered signed tokens (JWT), which need no read per request. They
cannot be revoked before they expire without a list of revoked tokens,
which is a session store again. One read by `_id` per request is cheap at
this scale.

- **Lifetime.** A session ends after 30 days without use, and 90 days
  after sign-in at the latest. `expiresAt` moves at most once a day, so
  reads do not turn into writes.
- **Expiry is checked on every read.** A TTL index also removes expired
  sessions, but it runs in the background and can be late, so it only
  cleans up.
- **Each sign-in makes a new token.** Signing out deletes the session.
  "Sign out everywhere" deletes all sessions of the user, through an index
  on `userId`.
- **The cookie** is `__Host-session`, with `HttpOnly`, `Secure`,
  `SameSite=Lax` and `Path=/`. When `WEB_URL` is `http://`, as in local
  development, it is `session` without `Secure`, because not every browser
  accepts secure cookies on `http://localhost`.

### Every route needs a session unless it says otherwise

A middleware in front of the whole router turns the cookie into a user, or
answers `401`. The open routes are a short list: `/health`, `/ready`, the
two GitHub routes, and the development sign-in below. `GET /events` is the
other exception: it checks a ticket instead.

A new route is therefore closed by default. A test walks the registered
routes and fails if one outside the list answers without a session.

Handlers take the user from the request context, and `DevOwnerID` leaves
them. The board service does not change: it already works for any owner.

A project of another user stays a `404`, not a `403`, so ids reveal
nothing.

### Cross-site requests

A cookie is sent by the browser whoever wrote the page, so writes need a
check that they come from our own:

- `SameSite=Lax` keeps the cookie off cross-site writes.
- The API also runs Go's `http.CrossOriginProtection`, which refuses
  unsafe methods by `Sec-Fetch-Site` and `Origin`. Behind the rewrite the
  `Host` header is the API's, so the web origins in `WEB_ORIGINS` are
  added as trusted. No CSRF token is needed in forms.
- Both let cross-site `GET`s through, so **no `GET` may change data**. The
  GitHub callback has to, and `state` protects it.

### Responses are never cached on the way

Vercel can cache responses that come through an external rewrite, following
the headers the API sends. Every API response gets
`Cache-Control: private, no-store`, so one user's data cannot be served to
another. TanStack Query remains the only cache.

### A ticket opens the WebSocket

`POST /auth/events-ticket`, sent through the rewrite with the session
cookie, returns a random ticket. The browser opens
`GET /events?ticket=…` on the API's origin with it.

- **Single use, 30 seconds.** The ticket is stored hashed in an
  `event_tickets` collection and deleted as it is read, so it works
  whichever instance gets the socket. As with sessions, expiry is checked
  on read and a TTL index cleans up.
- **In the query string**, because a browser cannot set headers on a
  WebSocket. Query strings can end up in a host's logs; a ticket found
  there has already been used or has expired.
- **The socket ends with its session.** The ticket carries the session,
  and the server checks it is still there at each 30-second ping. A
  signed-out tab, on any instance, stops receiving events within that
  time.
- The `Origin` check from ADR-0004 stays.
- The client asks for a new ticket on every reconnect. If that answers
  `401`, the user is signed out and the client stops retrying.

### Development sign-in

Running locally must not need a GitHub OAuth app. With
`AUTH_DEV_LOGIN=true`, `POST /auth/dev` signs in as a development user,
and the sign-in page shows a button for it. The user has the id that is
`DevOwnerID` today, so **local data keeps working and nothing is
migrated**.

- It is off by default, and `docker-compose.yml` turns it on.
- The API refuses to start with it when `APP_ENV` is `production` or when
  `WEB_URL` is `https://`. `APP_ENV` alone is not enough, as it defaults to
  `development` and is easy to forget.
- The API also refuses to start when neither sign-in is configured.

### Web app

- `GET /auth/me` returns the signed-in user. The app asks for it first,
  and shows `/sign-in` on a `401`.
- A `401` on any later call means the session ended. The app goes to
  `/sign-in` and comes back to the same page after.
- Signing out, or a `401`, **empties the query cache**, so the next person
  on the same browser does not see the last one's data.
- The live connection starts only once the user is known.
- The header gets a menu with the name, avatar, "Sign out" and "Sign out
  everywhere".
- The guard is in the client. The static shells hold no data, and the API
  is what protects it.

### Rollout

Phase 4 starts with these, one pull request each:

1. API: `internal/auth` with users, sessions and the development sign-in;
   `GET /auth/me` and signing out; `no-store` and the cross-origin check.
   Requests without a session still act as the development user.
2. API: GitHub sign-in and the allowed ids.
3. API: the events ticket. Sockets without one are still accepted.
4. Web: the sign-in page, the guard, the user menu, and the ticket.
5. API: sessions and tickets become required, and the fallback to the
   development user is removed.

The fallback keeps the app working between pull requests. It is safe only
because nothing is deployed, so step 5 must land before any deployment.

## Consequences

- Each browser sees only its own user's projects, live updates included,
  and the app can be deployed.
- No passwords, tokens of other services or email addresses are stored.
  The cost is that we have no way to reach a user.
- Sign-in depends on GitHub. While it is down, signed-in users carry on
  but nobody new gets in, and losing the GitHub account means losing
  access. A second identity on the account would solve that, and the model
  has room for it.
- Every request costs one more read. If that ever matters, sessions can be
  cached in memory for a few seconds, which delays sign-out by as much.
- A signed-out tab can receive events for up to 30 seconds. They carry ids
  and versions, not content (ADR-0004).
- Preview deployments of the web app have other addresses than `WEB_URL`,
  so GitHub sign-in does not work on them. They need their own OAuth app,
  or no sign-in.
- Tests that call the API have to sign in first. The test helper does it
  once, so most tests do not change.
- The time zone of reports stays a query parameter. ADR-0005 left room for
  a user setting, but the browser's zone is right in the common case.
- Deleting an account, exporting its data and rate limits are still
  missing, and have to exist before sign-up is opened to anyone.
