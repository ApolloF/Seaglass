# Seaglass control API

A local API for scripts and other programs: read the library, add games by hand, change how a game starts and what it shows, correct and export playtime, start a game. [seaglass-cli](cli.md) is a thin client for it; anything else can talk to the pipe directly.

> On by default. *Settings → General → Scripts → Let scripts and other apps control Seaglass* off closes the pipe at once (and refuses further calls on connections still open), and seaglass-cli then says so without starting anything. Development builds (`version` "dev") never open it.

## Trust

Any program running as your Windows user can use the pipe, and Seaglass asks nothing: no file picker, no Yes/No dialog, even for changing the program a game starts. That is on purpose, for scripts, but it means a program you run can change what Play starts. Every change is written to Seaglass's log (`%APPDATA%\Seaglass\seaglass.log`) as one line starting with `api:`, with the method, the game's id and what changed (paths and arguments included). If you don't use scripts, turn the switch off.

Other Windows users and other PCs can't reach the pipe (see below). Nothing in this API deletes saves, playtime files or store accounts; `removeGame` only removes games added by hand.

## Connecting

- **Transport:** the named pipe `\\.\pipe\seaglass`. Only the current Windows user can connect: the pipe's DACL grants access to that user alone (not even administrators), and remote clients are refused.
- **Who serves it:** Seaglass, while it runs (window or tray), once it has started up. When it isn't running, start `Seaglass.exe --for-cli`: like `--tray` (no window), except that a downloaded update waits for the next normal start. A second `--for-cli` while Seaglass runs does nothing.
- **Clients should check the server:** `GetNamedPipeServerProcessId`, then compare the owner of that process with the current user, so another account can't pose as Seaglass.

## Messages

[JSON-RPC 2.0](https://www.jsonrpc.org/specification), one JSON object per line (UTF-8, `\n`-terminated). A request is at most 1 MB; an answer can be up to 16 MB (`games` with a large library), so read lines with a buffer that big. Requests on one connection may overlap; answers carry the request's `id`. A request without `id` is a notification and gets no answer.

```json
{"jsonrpc":"2.0","id":1,"method":"setGame","params":{"id":12,"favorite":true}}
{"jsonrpc":"2.0","id":1,"result":{"id":12,"title":"Hades","favorite":true, …}}
```

Errors use the standard codes (`-32700` parse error, `-32600` invalid request, `-32601` unknown method, `-32602` bad params) and `-32000` for a valid call that didn't work, with the reason in `message`. Params with a field the method doesn't have are bad params (`-32602`), so a misspelt option never does nothing quietly.

Paths in params must be absolute (`-32602` otherwise). Times are unix seconds, durations whole seconds.

## Versioning

`status` returns `protocol` (now **1**). New methods and fields can be added within a version; clients ignore fields they don't know. A change that breaks clients raises the version.

## Methods

| Method | Params | Result |
|---|---|---|
| `status` | – | `{protocol, version, playing?}` (`playing`: the id of the game running now) |
| `games` | – | every game, as *Game* objects, sorted by title |
| `game` | `{id}` | *Game* |
| `addGame` | `{name, program, args?, folder?, quitArgs?, saves?}` | `{game, saves?: {added, reason?}}` |
| `removeGame` | `{id}` | the removed *Game* (only games added by hand) |
| `setGame` | `{id, title?, hidden?, favorite?, collections?, padMode?}` | *Game* |
| `setLaunch` | `{id, program?, args?, quitArgs?}` | *Game* |
| `resetLaunch` | `{id}` | *Game* |
| `setMeta` | `{id, description?, developers?, publishers?, genres?, releaseDate?}` | *Game* |
| `setArt` | `{id, kind, file}` | *Game* |
| `setMatch` | `{id, steamAppId, name}` | *Game* |
| `refreshMetadata` | `{id}` | `true` (fetched in the background) |
| `playtime` | `{id}` | *Playtime* |
| `setPlaytime` | `{id, seconds}` | *Playtime* |
| `addPlaytime` | `{id, seconds}` (negative takes time away) | *Playtime* |
| `undoPlaytime` | `{id}` | *Playtime* |
| `exportPlaytime` | `{csv?}` | `[{id, title, playtime, storePlaytime, lastPlayed}]`, or with `csv` the same as CSV text (one string) |
| `play` | `{id}` | `true` once the launch has started |
| `rescan` | – | `true` (the scan runs in the background) |
| `cli` | `{args, cwd}` | `{output}` or `{text}` (see below) |

**Game:** the library's record, the same the interface gets: `{id, key, title, customTitle?, sortTitle, source, sourceLabel, installed, dir, exe?, args?, workDir?, launchUri?, userExe?, quitArgs?, favorite?, hidden?, padMode?, collections?, playtime?, lastPlayed?, storePlaytime?, steamAppId?, meta?, user?, …}`. `meta` already shows what you set with `setMeta` over the store's details; `user` holds only what you set.

**Playtime:** `{playtime, storePlaytime, lastPlayed, fixes: [{at, old, new}]}`. `playtime` is what Seaglass tracked for the person playing on this PC (all their PCs together, corrections included); `storePlaytime` what Steam recorded (the interface shows the larger); `fixes` the corrections made on this PC that `undoPlaytime` can still take back, oldest first.

### Notes

- **addGame** adds a game by hand: `source` `manual`, shown as *Added by hand* (a library of its own in the sidebar, which can be hidden like the others). `program` must be an existing `.exe`, `.cmd` or `.bat`; `folder` (default: the program's folder) is the game's folder. Scans and store accounts never change such a game or mark it uninstalled. It's refused when a game Seaglass found already has that folder (`already in the library as <id> <title>: use game launch`: change that game's launch options instead) or another game added by hand starts the same program. Arguments are one line of plain text, at most 2000 characters; a script's arguments can't have `& | < > ^ % !` or an unclosed quote. `quitArgs` only work with a program outside the game's folder (a launcher or script). Details and art are fetched as for any game. With `saves` (an existing folder), Seaglass then asks Syncer to sync and back it up, labelled with the game's name, waiting up to 2 minutes. The game is added either way: `saves.added` says whether Syncer took the folder, `reason` why not (Syncer missing, switched off for other apps, too old for this, still busy, or its own error).
- **removeGame** only removes games added by hand; for any other game use `setGame` with `hidden: true` (it stays hidden, with its playtime, until shown again).
- **setGame** changes only the fields given. `title` `""` goes back to the found title. `collections` replaces the game's collections (tidied: trimmed, repeats dropped). `padMode` is `auto`, `native`, `xbox` or `steam`.
- **setLaunch** changes the fields given and keeps the rest (`args: ""` clears them). A new `program` must be an existing `.exe`, `.cmd` or `.bat`; for a game added by hand it becomes the game's identity, so it can't be another such game's. Games that start through their store (Steam, Epic, …) are refused, as in the interface. Scans keep what was set. **resetLaunch** goes back to how the scan found the game (a console game: its emulator); a game added by hand keeps its program and loses its arguments.
- **setMeta** sets what the game shows in place of the store's details; refreshes and a new match never touch it. A field set to `""` or `[]` goes back to the store's. Lists are at most 20 names of at most 100 characters; `description` at most 10,000 characters (line breaks allowed); `releaseDate` is `YYYY-MM-DD`.
- **setArt** stores a picture as the game's `cover`, `backdrop`, `hero` or `logo` and keeps it through refreshes, like choosing one in the interface. `file`: PNG, JPEG or WebP, at most 20 MB and 24 megapixels. It's stored the way downloaded art is: a backdrop is cropped to 16:9 and must be at least 1280 wide after that, a logo must be wider than it is tall, and everything is re-encoded (JPEG, PNG for logos) and scaled down to the size Seaglass keeps.
- **setMatch** says which Steam game this is (`name` required, at most 200 characters); its details and art are fetched again.
- **setPlaytime / addPlaytime / undoPlaytime** correct the total the person playing on this PC sees, and are refused while that game runs. The correction is kept in this PC's playtime file (the one Syncer syncs between PCs), so the other PCs show the corrected total too; time played afterwards adds to it. `setPlaytime` makes the total exactly `seconds`; `addPlaytime` never takes it below 0. `undoPlaytime` takes back the last correction made on this PC (`no correction made on this PC` otherwise; corrections made on another PC are undone there). The last 50 corrections per game can be undone. A game Seaglass can't record playtime for (no store id and no usable title), or a playtime file that can't be read, can't be corrected. A Seaglass older than this on another PC ignores corrections and shows the uncorrected total.
- **play** starts the game the way Play does, without opening the window; it fails while another game runs.
- **cli** is what seaglass-cli sends: the words typed after `seaglass-cli` (`args`) and the terminal's folder (`cwd`, absolute), against which relative paths are taken. Seaglass reads the command, so the CLI needs no update when commands are added. The answer is `{output: <the method's result>}`, or `{text}` for text to print as it is (`help`, `playtime export --csv`). A command that's wrong (unknown, missing an argument, a game that isn't found or matches several) is `-32602`.
