# Changelog

Entries use the Prometheus format. Each release heading is `## <version> / <date>`
and must match the VERSION file when develop is merged into master.

Each entry is one line, starting with one of these tags:
- `[CHANGE]` is anything a user must act on (breaking).
- `[FEATURE]` is new capability.
- `[ENHANCEMENT]` improves existing capability.
- `[BUGFIX]` fixes a bug.

Only write changes a user will notice. Internal changes appear in the generated
release notes from pull request labels, not here.

## main / unreleased

* [FEATURE] `billcycle admins` adds an Admin, or gives somebody a temporary password, on the server.
* [FEATURE] Staff sign in to admin with a username and password. Five wrong passwords in a row lock the account for 15 minutes, and a session ends after an hour unused or 12 hours at most.
* [FEATURE] Somebody given a temporary password chooses their own at their first sign-in, against rules checked as they type.
* [FEATURE] Your profile: your name and email, your password, and where you are signed in, with a way to sign out anywhere else.
* [FEATURE] Settings › Team adds people with a role and a temporary password, changes roles, unlocks and turns accounts off; Settings › Roles shows what each role can do.
* [FEATURE] Settings › General keeps the business's name, address and tax number, how customers reach it, its time zone and how dates are written, and whether customers are billed in one currency or choose from those offered. Each setting says who last changed it, and a new time zone says what moves with it before it is saved.

## 0.1.0 / 2026-12-07

* [FEATURE] Initial release.
