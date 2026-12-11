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

3. **Staged uploads are cleaned up, and the parts list is written atomically**
   (`e9bb4a0`). The only `os.Remove` in `ParseMultipartForm` covered one
   specific `upload`+`copy_data` conflict; every other failure left a
   full-sized file in the temp directory permanently, and unreachably — both
   parse functions return `(nil, nil, err)`, discarding the map that holds the
   paths. The handlers now defer `node.RemoveAllFormFiles` over whatever they
   stage but do not consume. Separately, `parts.json` was rewritten with a
   truncating `WriteFile` once per chunk; it is the only record of which
   chunks have arrived, so a crash or `ENOSPC` part way through left a
   document that would not parse and an upload that could not be finished.
   Write-and-rename now.
4. **Chunk arrival is visible, and each chunk is checksummed** (`cbfdc78`).
   `GET /node/<id>` serves a `parts` object listing the chunks that have
   arrived, by one-based number, with the md5 of each — a view of
   `parts.json`, `bson:"-"`, omitted entirely for any node that is not
   mid-upload. Without it a client that lost its connection can only probe by
   sending a chunk and seeing whether it is rejected as immutable, which costs
   as much as uploading it, so resume is all or nothing. The md5 it reports
   had to be made real: `ParseMultipartForm` checksummed only the file named
   `upload`, and chunks are named by part number, so the slot `parts.json`
   keeps for a part md5 was empty on every chunk.
5. **Multipart params are read properly** (`2f9c0eb`) — the one that makes a
   rebuild possible at all. See the section below.

Still open:

- Staging the **parts** directory on local disk too, so a chunked upload crosses
  NFS once (the merge) instead of twice (parts in, merge out). Today `addPart`
  moves each part into `<node>/parts/<n>` in the data tree.
- Moving the merge out of the request, as upstream did in v0.9.26. The per-node
  lock bounds the damage to one node, but the client still waits through a
  full-file copy on its last chunk.
- Resource bounds on a slow client. `main.go` sets `ReadTimeout` and
  `WriteTimeout` to **48 hours**, which is the only way to permit a large slow
  upload when the deadline covers the whole request body — but it means a
  stalled or dead connection holds a goroutine, a descriptor and a staged file
  for two days. Go gained `ReadHeaderTimeout` and `IdleTimeout` long after this
  code was written, and neither is set. Chunking helps on its own, since each
  request's deadline then covers one chunk rather than the whole file.

## Do not ship a rebuild without this branch

A rebuild of the stock 0.9.2 source with a current Go toolchain produces a
server that **silently ignores every multipart form parameter**, and abandons
the rest of the request when it meets one. `parts=N`, `parts=close`,
`file_name`, `copy_data` and `attributes_str` are all affected — that is the
whole chunked-upload protocol. The request succeeds and the node is created;
the parameter is just not there.

`ParseMultipartForm` read a param with a single `part.Read` and then
`if n == 0 || err != nil { break }`. `mime/multipart` returns the last bytes
of a part together with `io.EOF` (`partReader.Read`, tail: `if p.n == 0 {
return n, p.err }`), so a param small enough to sit in the buffer — every param
this server accepts — arrives as `(n > 0, io.EOF)` and is thrown away along
with everything after it. The file branch is unaffected, because `io.Copy`
handles a trailing `EOF` correctly; that is why uploads work and params do not.

Whether the 2017 production binary has the same behaviour is **unverified** —
it depends on the `mime/multipart` implementation of the Go it was built with,
and the live Workspace client sends no multipart params, so production
exercises none of this. Either way, the fix is in `2f9c0eb` and
`request/request_test.go` pins it: of those tests, the whole-body case dropped
the param entirely before the fix, and the one-byte-per-read case kept one byte
of four hundred.

## Upstream status, for context

MG-RAST/Shock master has since moved to the official MongoDB Go driver (mgo
cannot talk to MongoDB 6.0+) and supports migrating an old installation by
rebuilding node metadata from the `<id>.bson` sidecars with `--reload`, rather
than stepping MongoDB through every major version. Upgrading from this base
would run four data-update passes — ACL v2 and Node v2 (v0.9.5), Node v3 and
Node v4 (v0.9.7) — all of which apply here, Node v4 being a full-corpus rewrite.
See upstream `docs/migration.md` on `upstream-master`.
