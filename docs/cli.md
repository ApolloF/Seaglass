# seaglass-cli

`seaglass-cli.exe` controls Seaglass from a terminal or a script: add games by hand (including `.cmd` and `.bat` launchers), change how a game starts and what it shows, correct and export playtime, start a game. It talks to Seaglass's [control pipe](api.md); Seaglass itself reads each command, so the CLI rarely changes between versions.

## Where it is

- **Installed:** next to Seaglass, `%LOCALAPPDATA%\Programs\Seaglass\seaglass-cli.exe` (or the folder you chose). The installer puts it there and the uninstaller removes it. It isn't put on `PATH`: call it by its full path, or add the folder to `PATH` yourself.
- **Portable:** download `seaglass-cli.exe` from the same release as `Seaglass.exe` and put it in the same folder (it starts the `Seaglass.exe` next to it).
- **After an in-app update:** the updater replaces only `Seaglass.exe`, so a CLI from an older version stays. That's fine: the commands are read by Seaglass. If the CLI ever says `reinstall Seaglass to update the CLI`, run the latest installer (or download the release's `seaglass-cli.exe`).

## How it works

- If Seaglass isn't running, the CLI starts it in the tray (`Seaglass.exe --for-cli`, no window, a downloaded update waits) and waits up to 30 seconds for it.
- *Settings → General → Scripts → Let scripts and other apps control Seaglass* must be on (it is by default). When it's off, every command, `help` included, exits with code 3 and starts nothing.
- The answer is printed as JSON (indented) on stdout; errors go to stderr, starting with `seaglass-cli:`.
- Every `<game>` is a game's id (see `games`) or its exact title in any case. When none or several games match, the error lists the closest ones with their ids.
- Paths can be relative to the current folder.
- Durations: `90m`, `12h30m`, `2h`, `45s` or plain seconds (`3600`); `playtime add` also takes `-90m` and `+2h`.
- Commands wait up to 2 minutes for an answer (`game add --saves` 3 minutes: Seaglass gives Syncer up to 2 to take the folder); `--timeout <duration>` before the command changes that (`seaglass-cli --timeout 10m game add …`).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | done |
| 1 | the command didn't work (the reason is on stderr: `Hades is running`, `no correction made on this PC`, …) or no answer in time |
| 2 | the command is wrong (unknown command or option, missing argument, a game that isn't found or matches several) |
| 3 | Seaglass isn't available: control by scripts is off, it didn't start, the pipe isn't this user's, or the CLI doesn't match Seaglass |

## Trust

Any program running as your Windows user can do what this CLI does, without Seaglass asking: no file picker, no Yes/No dialog, even for the program a game starts. Each change is logged in `%APPDATA%\Seaglass\seaglass.log` (lines starting with `api:`). If you don't use scripts, turn the switch off. Other Windows users can't reach the pipe, and the CLI refuses a pipe served by another user's program. Nothing here deletes saves or playtime; `game remove` only removes games added by hand.

## Commands

### status

```
> seaglass-cli status
{
  "protocol": 1,
  "version": "v1.14.0",
  "playing": 12
}
```

`playing` is the id of the game running now (left out when none is).

### games

Every game in the library (as in [api.md](api.md), *Game*), sorted by title.

```
> seaglass-cli games
[
  {
    "id": 12,
    "key": "d:\\games\\hades",
    "title": "Hades",
    "sortTitle": "hades",
    "source": "steam",
    "sourceLabel": "Steam",
    "installed": true,
    "dir": "D:\\Games\\Hades",
    …
  },
  …
]
```

### game show \<game\>

```
> seaglass-cli game show hades
{
  "id": 12,
  "title": "Hades",
  "source": "steam",
  "playtime": 81240,
  …
}
```

### game add --name N --program P [--args A] [--folder F] [--quit-args Q] [--saves S]

Adds a game by hand. `--program` is an `.exe`, `.cmd` or `.bat`; `--folder` (default: the program's folder) is the game's folder. It shows under *Added by hand* and scans never change it. A game Seaglass already found in that folder is refused: change its launch options with `game launch` instead. `--quit-args` make the same program close the game (only for a launcher or script outside the game's folder). `--saves` has Syncer sync and back up the game's save folder; the game is added even when that doesn't work, and `saves.reason` says why.

```
> seaglass-cli game add --name "Skylanders Giants" --program C:\Emulators\Portal\boot.cmd --args "-giants" --saves "D:\Saves\Skylanders"
{
  "game": {
    "id": 214,
    "key": "manual:c:\\emulators\\portal\\boot.cmd",
    "title": "Skylanders Giants",
    "source": "manual",
    "sourceLabel": "Added by hand",
    "installed": true,
    "dir": "C:\\Emulators\\Portal",
    "exe": "C:\\Emulators\\Portal\\boot.cmd",
    "args": "-giants",
    …
  },
  "saves": {
    "added": true
  }
}
```

### game remove \<game\>

Only games added by hand. For any other game, hide it: `game set <game> --hidden on`.

```
> seaglass-cli game remove 214
{
  "id": 214,
  "title": "Skylanders Giants",
  …
}
```

### game set \<game\> [--title T] [--hidden on|off] [--favorite on|off] [--collections a,b] [--pad-mode auto|native|xbox|steam]

Changes only what's given. `--title ""` goes back to the found title; `--collections ""` takes the game out of every collection.

```
> seaglass-cli game set hades --favorite on --collections "Roguelikes,Finished"
{
  "id": 12,
  "title": "Hades",
  "favorite": true,
  "collections": [
    "Roguelikes",
    "Finished"
  ],
  …
}
```

### game launch \<game\> [--program P] [--args A] [--quit-args Q] / game launch \<game\> --reset

Changes how the game starts; what isn't given stays (`--args ""` clears the arguments). Games that start through their store are refused, as in the interface. `--reset` goes back to how the scan found the game. Refused while the game runs.

```
> seaglass-cli game launch hades --args "-windowed"
{
  "id": 12,
  "exe": "D:\\Games\\Hades\\x64\\Hades.exe",
  "args": "-windowed",
  "userArgs": true,
  …
}
```

### game meta \<game\> [--description D] [--developers a,b] [--publishers a,b] [--genres a,b] [--release-date YYYY-MM-DD]

What the game shows in place of the store's details; refreshes never overwrite it. `""` goes back to the store's.

```
> seaglass-cli game meta "skylanders giants" --genres "Action,Platformer" --release-date 2012-10-21
{
  "id": 214,
  "meta": {
    "genres": [
      "Action",
      "Platformer"
    ],
    "releaseDate": "2012-10-21",
    "releaseYear": 2012,
    …
  },
  "user": {
    "genres": [
      "Action",
      "Platformer"
    ],
    "releaseDate": "2012-10-21"
  },
  …
}
```

### game art \<game\> cover|backdrop|hero|logo \<file\>

A PNG, JPEG or WebP file (at most 20 MB) as the game's art, kept through refreshes. A backdrop is cropped to 16:9 and must be at least 1280 pixels wide; a logo must be wider than tall.

```
> seaglass-cli game art 214 cover .\giants-cover.png
{
  "id": 214,
  "meta": {
    "cover": "/art/3f1c…9a.jpg",
    "artOverrides": [
      "cover"
    ],
    …
  },
  …
}
```

### game match \<game\> \<steamAppId\> [--name N]

Says which Steam game this is (the name defaults to the game's title now) and fetches its details and art again.

```
> seaglass-cli game match "sable run" 1225570 --name "Unpacking"
{
  "id": 9,
  "title": "Unpacking",
  "steamAppId": 1225570,
  "matchHow": "Chosen by you",
  …
}
```

### game refresh \<game\>

Fetches the game's details and art again, in the background.

```
> seaglass-cli game refresh hades
true
```

### playtime \<game\>

```
> seaglass-cli playtime hades
{
  "playtime": 81240,
  "storePlaytime": 90120,
  "lastPlayed": 1797436970,
  "fixes": []
}
```

`playtime` is what Seaglass tracked for the person playing on this PC, all their PCs together; `storePlaytime` what Steam recorded (Seaglass shows the larger); `fixes` the corrections made on this PC that `playtime undo` can take back.

### playtime set \<game\> \<duration\>

Corrects the total to exactly that. The correction travels to the person's other PCs with the rest of their playtime (an older Seaglass on another PC ignores it and shows the uncorrected total). Refused while the game runs.

```
> seaglass-cli playtime set hades 30h
{
  "playtime": 108000,
  "storePlaytime": 90120,
  "lastPlayed": 1797436970,
  "fixes": [
    {
      "at": 1797440000,
      "old": 81240,
      "new": 108000
    }
  ]
}
```

### playtime add \<game\> \<±duration\>

Adds time, or takes it away with `-` (never below 0).

```
> seaglass-cli playtime add hades -90m
{
  "playtime": 102600,
  …
}
```

### playtime undo \<game\>

Takes back the last correction made on this PC (the last 50 can be undone, newest first).

```
> seaglass-cli playtime undo hades
{
  "playtime": 108000,
  …
}
```

### playtime export [--csv]

Every game's playtime. With `--csv`, a CSV table ready for a spreadsheet:

```
> seaglass-cli playtime export --csv > playtime.csv
> type playtime.csv
id,title,playtime,storePlaytime,lastPlayed
12,Hades,108000,90120,1797436970
214,Skylanders Giants,0,0,0
```

Without `--csv`:

```
> seaglass-cli playtime export
[
  {
    "id": 12,
    "title": "Hades",
    "playtime": 108000,
    "storePlaytime": 90120,
    "lastPlayed": 1797436970
  },
  …
]
```

### play \<game\>

Starts a game the way Play does, without opening the window.

```
> seaglass-cli play "skylanders giants"
true
```

### rescan

Looks for games again, in the background.

```
> seaglass-cli rescan
true
```

### help

Prints the list of commands (as Seaglass knows them).

### call \<method\> [json]

Calls a [pipe method](api.md) directly; paths in the params must be absolute.

```
> seaglass-cli call setGame "{\"id\":12,\"hidden\":true}"
{
  "id": 12,
  "hidden": true,
  …
}
```
