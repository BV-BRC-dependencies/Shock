# BV-BRC vendored Shock

This is a vendored copy of [MG-RAST/Shock](https://github.com/MG-RAST/Shock)
pinned at the commit that BV-BRC runs in production, so that local changes have
a home and a reviewable history against upstream.

**Base: upstream `85581dd9f42db2d9091cd80e47d4c26b2b4c0b00` — "Version 0.9.2",
2014-10-09.** Upstream never tagged 0.9.2 (its tags jump `v0.9` → `v0.9.4`), so
the base is identified by commit, not tag.

## Branches

| Branch | What it is |
|---|---|
| `bvbrc-0.9.2` (default) | The production base plus BV-BRC changes. Work goes here. |
| `upstream-0.9.2` | Upstream history up to the base commit, unmodified. |
| `upstream-master` | MG-RAST master as of vendoring, for diffing and cherry-picks. |

`git diff upstream-0.9.2..bvbrc-0.9.2` is therefore exactly the BV-BRC delta.

Upstream can be re-fetched at any time:

```bash
git remote add mgrast https://github.com/MG-RAST/Shock.git
git fetch mgrast
```

## How the base commit was identified

The running service is `/vol/patric3/production/shock/bin/shock-server`, a
symlink to `shock-server-old-for-mongo-2.4` (12,489,064 bytes, dated
2017-08-31, md5 `da1bcece6e39923d362c6289187a7d2f`; byte-identical to
`~olson/shock-server-walnut-production`). It was built inside a dev_container —
the embedded source paths are rooted at
`/disks/kb/git/dev_container/tmp/go_build.tmp/src/`.

Five independent checks place it at `85581dd` and nowhere else:

1. **Stamped version.** `shock-server/main.go` emits `V: "[% VERSION %]"`,
   substituted at build time from the repo's `VERSION` file. The live
   `GET /` reports `0.9.2`, and `VERSION` held `0.9.2` only between `85581dd`
   (2014-10-09) and `1b65359` (2014-11-24, → 0.9.3) — an eight-commit window.
2. **Info-response shape.** The live `/` response carries exactly
   `attribute_indexes, contact, documentation, id, resources, type, url,
   version`. v0.9.5 added `auth`, `anonymous_permissions` and `server_time` to
   that struct; none are present. So the build predates v0.9.5 independently of
   the version stamp.
3. **Within the window**, three commits are excluded by strings in the binary:
   no `Log rotation enabled` (so before `0f9f810`), no `oauth_url:` (before
   `bc0174c`), and `received pointer to empty user object` is still present
   (before `7cbc338`).
4. **The mgrast auth package is not linked** — `mgrast_oauth_url not set in
   configuration` and the `firstname` struct tag are both absent. `6a7f6cb`
   uncommented that import, so the build is older than `6a7f6cb`, leaving
   `85581dd` as the only candidate. Corroborating: `e67426a` requires a token to
   contain the literal string `globus`, and BV-BRC tokens do not — had it been
   in this build, every BV-BRC token would be rejected.
5. **No local files.** Every one of the 56 `MG-RAST/Shock` `.go` files compiled
   into the binary exists in `85581dd`, and the only server file absent from the
   build is `shock-server/auth/mgrast/mgrast.go`, exactly as the commented-out
   import predicts. (This rules out added or removed files; it does not by
   itself rule out in-place edits, but no string tested diverges from `85581dd`.)

## Dependencies

Every non-stdlib import in this tree comes from a single repo,
`github.com/MG-RAST/golib` — `goconfig/config`, `go-uuid/uuid`, `log4go`, `mgo`,
`mgo/bson`, `stretchr/codecs`, `stretchr/goweb`, plus `clbanning/x2j` pulled in
transitively. The tree predates Go vendoring (upstream vendored at v0.9.11), so
a build needs golib on `GOPATH`. It is mirrored at
`BV-BRC-dependencies/golib` (full history, `master` at `86643de`).

**Pin golib at `7d7ad0f` (2015-05-15).** The exact revision used for the 2017
production build is not recorded, but it is very likely this one: golib had no
commits at all between 2015-05-15 and the 2017-08-31 build. The choice is in
any case close to immaterial — between `9c16ffc` (the newest golib commit
predating this Shock source) and `7d7ad0f`, the only changes to packages this
tree compiles are import ordering and formatting, with no semantic difference.

## Deployment facts worth knowing

- Config: `/vol/patric3/production/shock/conf/shock.cfg.<host>`; launched by
  `start_service` under `daemonize`, monitored by monit.
- Auth is the Globus plug-in pointed at `https://p3.theseed.org/goauth/token`;
  `mgrast_oauth_url` is unset.
- `[Paths] data=/disks/shock/Shock/data`. The temp directory is **not
  configurable** — it is hardcoded as `<data>/temp` in six places
  (`request/request.go:76,121`, `node/fs.go:115`, and the index builders), and
  this is still true on upstream master.
- Nodes are reachable to clients as
  `https://p3.theseed.org/services/shock_api/node/<uuid>`; the Workspace stores
  that published URL in its `shocknode` field.

## Changes planned on `bvbrc-0.9.2`

Nothing is applied yet. The candidates, in the order they are likely to be
wanted:

1. **Per-node parts lock.** `node/util.go` has a single server-wide semaphore
   (`partLock: make(chan bool, 1)`) that `node/update.go` takes around the whole
   part-handling block — including `SetFileFromParts`, which concatenates and
   md5s the entire file. Every `PUT /node/<id>` passes through it, so one large
   chunked upload serialises all uploads server-wide. Upstream fixed this in
   v0.9.9 (per-node mutex) after a concurrency fix in v0.9.8 and a deadlock fix
   in v0.9.12; those are the commits to backport.
2. **Configurable temp directory.** Add `[Paths] temp`, replace the six
   hardcoded `<data>/temp` interpolations, and route the landings through a
   rename-or-copy helper — `util.CopyFile` already exists in the tree. Required
   before temp can live on local disk while data is on NFS: every landing is a
   bare `os.Rename` with no `EXDEV` fallback, and `node/fs.go:20` **discards**
   the rename error, so a cross-device temp would silently produce nodes with
   correct size and md5 metadata and no data file.
3. Optionally, staging the parts directory on local disk too, so a chunked
   upload crosses NFS once (merge) instead of twice (parts in, merge out).

## Upstream status, for context

MG-RAST/Shock master has since moved to the official MongoDB Go driver (mgo
cannot talk to MongoDB 6.0+) and supports migrating an old installation by
rebuilding node metadata from the `<id>.bson` sidecars with `--reload`, rather
than stepping MongoDB through every major version. Upgrading from this base
would run four data-update passes — ACL v2 and Node v2 (v0.9.5), Node v3 and
Node v4 (v0.9.7) — all of which apply here, Node v4 being a full-corpus rewrite.
See upstream `docs/migration.md` on `upstream-master`.
