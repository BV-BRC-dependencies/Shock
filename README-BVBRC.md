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

## Building and testing

The tree predates Go modules, so it builds in GOPATH mode — which still works
with a current toolchain (verified with Go 1.25.6):

```bash
G=/tmp/shock-gopath
mkdir -p $G/src/github.com/MG-RAST
git clone https://github.com/BV-BRC-dependencies/Shock.git $G/src/github.com/MG-RAST/Shock
git clone https://github.com/BV-BRC-dependencies/golib.git $G/src/github.com/MG-RAST/golib
(cd $G/src/github.com/MG-RAST/golib && git checkout 7d7ad0f)

GO111MODULE=off GOPATH=$G go build -o shock-server github.com/MG-RAST/Shock/shock-server
GO111MODULE=off GOPATH=$G go test -race github.com/MG-RAST/Shock/shock-server/...
```

The directory name must be `MG-RAST/Shock`: the import paths in the source are
unchanged, and nothing is gained by rewriting them.

`go vet` reports two pre-existing `unreachable code` warnings in `node/db.go`,
and `gofmt -l` flags six files that were already unformatted at the base commit
(modern gofmt rewrites `//comment` to `// comment`). Neither is worth touching:
it would bury the BV-BRC delta in noise.

## Changes applied on `bvbrc-0.9.2`

1. **Per-node locking** (`d19d2f0`). `node/update.go` took a single server-wide
   semaphore (`partLock`, a channel of capacity one) around the part-handling
   block that *every* `PUT /node/<id>` passes through — and the last chunk of a
   parts upload holds it across `SetFileFromParts`, a full-file concatenate and
   md5. One large chunked upload therefore stalled every other upload on the
   server. Now one mutex per node id, taken once at the top of `Update` and
   released by `defer`, replacing six manual unlocks. This is upstream's v0.9.9
   fix but not its implementation: upstream's registry map is read and written
   from concurrent request goroutines with no mutex, which is a data race and,
   since Go 1.6, a runtime throw. Here the map is guarded and entries are
   reference counted. Tests in `node/util_test.go` (one deadlocks against the
   old semaphore), passing under `-race`.
2. **Configurable temp directory** (`223810b`). `[Paths] temp`, defaulting to
   `<data>/temp`; eleven hardcoded interpolations replaced. Crossing a
   filesystem boundary needed more than the config key: every move out of the
   staging directory was a bare `os.Rename`, which fails `EXDEV`, so
   `util.MoveFile` falls back to copy-and-delete via a `<dst>.part` staging
   name. Two of those moves discarded the error, `node/fs.go:20` being the one
   that matters — it recorded size and md5 for a data file it had failed to put
   in place, i.e. silent loss on every upload, which is exactly what a
   cross-device temp would have triggered. Tests in `util/util_test.go` exercise
   the fallback against a real second filesystem.

Still open:

- Staging the **parts** directory on local disk too, so a chunked upload crosses
  NFS once (the merge) instead of twice (parts in, merge out). Today `addPart`
  moves each part into `<node>/parts/<n>` in the data tree.
- Moving the merge out of the request, as upstream did in v0.9.26. The per-node
  lock bounds the damage to one node, but the client still waits through a
  full-file copy on its last chunk.

## Upstream status, for context

MG-RAST/Shock master has since moved to the official MongoDB Go driver (mgo
cannot talk to MongoDB 6.0+) and supports migrating an old installation by
rebuilding node metadata from the `<id>.bson` sidecars with `--reload`, rather
than stepping MongoDB through every major version. Upgrading from this base
would run four data-update passes — ACL v2 and Node v2 (v0.9.5), Node v3 and
Node v4 (v0.9.7) — all of which apply here, Node v4 being a full-corpus rewrite.
See upstream `docs/migration.md` on `upstream-master`.
