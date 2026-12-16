// Made-up library for `npm run dev:mock`: the games from the design canvas,
// covering every way a game can be found.
import type { Api } from "./api";
import type { Accounts, Achievement, Achievements, AppInfo, ControllerStatus, Game, MetaState, PadState, Profile, Saves, ScanState, Session, SessionAchievements, Settings, StepState, Startup, UpdateState } from "./types";
import { sessionActive } from "./types";

const now = Math.floor(Date.now() / 1000);
const day = 86400;

let nextId = 1;
function game(p: Partial<Game> & { title: string }): Game {
  const id = nextId++;
  return {
    id,
    key: `mock:${id}`,
    sortTitle: p.title.toLowerCase().replace(/^the /, ""),
    source: "steam",
    sourceLabel: "Steam",
    external: false,
    installed: true,
    dir: `D:\\Games\\${p.title}`,
    how: "Steam library",
    matchHow: "Steam library",
    confidence: 100,
    needsReview: false,
    addedAt: now - 90 * day,
    seenAt: now,
    ...p,
  };
}

let games: Game[] = [
  game({ meta: { description: "A fallen knight climbs a burning mountain to take back a crown that was never theirs. Brutal, fair combat and a world that remembers every choice.", developers: ["Ashgrove"], publishers: ["Ashgrove"], genres: ["Action", "RPG"], releaseYear: 2026, dualSense: "yes", accent: "#e8894a" }, title: "Ember Crown", source: "installer", sourceLabel: "Standalone", external: true, steamAppId: 1245620, how: "Game folder in D:\\Games", matchHow: "Matched by title", confidence: 95, playtime: 18 * 3600, lastPlayed: now - 3600, favorite: true, exe: "D:\\Games\\Ember Crown\\EmberCrown.exe", sizeBytes: 54e9 }),
  game({ title: "Hollow Tide", steamAppId: 413150, launchUri: "steam://rungameid/413150", playtime: 42 * 3600, lastPlayed: now - day, favorite: true, dir: "C:\\Program Files (x86)\\Steam\\steamapps\\common\\Hollow Tide", sizeBytes: 64e9 }),
  game({ title: "Neon Meridian", source: "installer", sourceLabel: "Standalone", external: true, how: "Installer entry in Windows", matchHow: "Matched by title", confidence: 85, playtime: 7 * 3600, lastPlayed: now - 3 * day, padMode: "steam", sizeBytes: 21e9 }),
  game({ title: "Starfall Protocol", source: "epic", sourceLabel: "Epic", how: "Epic Games library", matchHow: "Epic Games library", playtime: 64 * 3600, lastPlayed: now - 8 * day, sizeBytes: 38e9 }),
  game({ title: "Grimwald", source: "installer", sourceLabel: "Standalone", external: true, steamAppId: 1149460, how: "Installer entry in Windows", matchHow: "Matched by title", confidence: 95, playtime: 88 * 3600, lastPlayed: now - 15 * day, favorite: true, sizeBytes: 47e9 }),
  game({ title: "Quiet Harbor", source: "gog", sourceLabel: "GOG", gogId: "1207658924", how: "GOG Galaxy library", matchHow: "GOG Galaxy library", playtime: 12 * 3600, lastPlayed: now - 34 * day, sizeBytes: 9e9 }),
  game({ title: "Frostline", source: "xbox", sourceLabel: "Xbox", how: "Xbox app library", matchHow: "Xbox app library", playtime: 9 * 3600, lastPlayed: now - 40 * day, sizeBytes: 88e9 }),
  game({ title: "Iron Veil", source: "installer", sourceLabel: "Standalone", external: true, steamAppId: 1086940, how: "Installer entry in Windows", matchHow: "Matched by title", confidence: 95, addedAt: now - 3600, sizeBytes: 71e9 }),
  game({ title: "Sable Run", source: "folder", sourceLabel: "Folder", how: "Game folder in D:\\Games (Unity)", matchHow: "Not matched to a known game", confidence: 40, needsReview: true, addedAt: now - 2 * 3600, padMode: "steam", sizeBytes: 3e9 }),
  game({ title: "Lumen Drift", steamAppId: 620, launchUri: "steam://rungameid/620", addedAt: now - day, sizeBytes: 6e9 }),
  game({ title: "Kestrel", source: "steam", installed: false, playtime: 6 * 3600, lastPlayed: now - 400 * day }),
  game({ title: "Tidebreaker", source: "installer", sourceLabel: "Standalone", external: true, steamAppId: 2840770, how: "Installer entry in Windows", matchHow: "Matched by title", confidence: 85, playtime: 2 * 3600, lastPlayed: now - 2 * day, sizeBytes: 90e9 }),
  game({ title: "Brass Circuit", source: "folder", sourceLabel: "Folder", how: "Game folder in D:\\Games", matchHow: "Matched by title", confidence: 80, playtime: 3 * 3600, lastPlayed: now - 5 * day, padMode: "xbox", sizeBytes: 12e9 }),
  game({ title: "Copper Fields", source: "gog", sourceLabel: "GOG", installed: false, playtime: 21 * 3600, lastPlayed: now - 700 * day }),
  game({ title: "Lantern Keep", source: "manual", sourceLabel: "Added by hand", how: "Added by hand", matchHow: "Added by hand", confidence: 100, exe: "D:\\Tools\\Lantern\\start.cmd", userExe: true, playtime: 4 * 3600, lastPlayed: now - 6 * day }),
  // Console games on emulators, with two copies of one game (two regions).
  consoleGame("Tidewater Legends (BLES00001)", "Tidewater Legends", "PS3", "RPCS3", "BLES00001", { playtime: 5 * 3600, lastPlayed: now - 4 * day }),
  consoleGame("Tidewater Legends (BLES00002)", "Tidewater Legends", "PS3", "RPCS3", "BLES00002", {}),
  consoleGame("Kite Rally", "Kite Rally", "Wii", "Dolphin", "RKRE01", { playtime: 11 * 3600, lastPlayed: now - 6 * day, favorite: true }),
  consoleGame("Moonlit Derby", "Moonlit Derby", "GameCube", "Dolphin", "GMDE01", { addedAt: now - 1800 }),
  consoleGame("Harbor Karts 8", "Harbor Karts 8", "Wii U", "Cemu", "000500001010EC00", { playtime: 3 * 3600, lastPlayed: now - 20 * day }),
];

function consoleGame(t: string, base: string, platform: string, emulator: string, serial: string, p: Partial<Game>): Game {
  const emuDir = `C:\\Emulators\\${emulator}`;
  const exe = `${emuDir}\\${emulator.toLowerCase()}.exe`;
  const dir = `R:\\Games\\${platform}\\${base}`;
  const file = `${dir}\\${platform === "PS3" ? "PS3_GAME\\USRDIR\\EBOOT.BIN" : serial + ".iso"}`;
  const args = `--fullscreen "${file}"`;
  return game({
    title: t,
    source: "emulator",
    sourceLabel: platform,
    dir,
    exe,
    args,
    workDir: emuDir,
    how: `${emulator} game list`,
    matchHow: "Title from the game's files",
    sizeBytes: 4e9,
    console: { platform, emulator, emuDir, file, serial, title: base, exe, args },
    ...p,
  });
}

// ?games=N in the mock URL adds made-up games, to try the layouts with a
// bigger library; ?layout=console|orbit|deck picks the big picture layout.
const mockParams = new URLSearchParams(typeof location !== "undefined" ? location.search : "");
{
  const words = ["Ash", "Brine", "Cinder", "Dusk", "Echo", "Fable", "Glass", "Harbor", "Iris", "Jade", "Kiln", "Lark", "Moss", "North", "Onyx", "Pale"];
  const more = Math.min(2000, Number(mockParams.get("games")) || 0);
  for (let k = 0; k < more; k++) {
    const t = `${words[k % words.length]} ${words[(k * 7 + 3) % words.length]} ${Math.floor(k / words.length) + 1}`;
    games.push(game({ title: t, playtime: (k % 5) * 3600, lastPlayed: k % 3 ? now - (k + 2) * day : undefined, addedAt: now - (k + 30) * day, sizeBytes: (k % 9) * 7e9 }));
  }
}

// Each made-up game plays a part (a Steam favourite, a game that needs a
// check, …); the per-game states below go by that part, not the title, so
// a game can be shown under another name.
const part = new Map(games.map((g) => [g.id, g.title]));
const partOf = (g: Game) => part.get(g.id) ?? g.title;

// A real library for screenshots: window.mockLibrary (set before the app
// loads, from Seaglass tools/mockmeta) gives games real titles, metadata
// and art, keyed by the part they play; achievements likewise.
type RealGame = { title: string; steamAppId?: number; meta: Game["meta"]; game?: Partial<Game> };
type RealAchievements = { items: { name: string; desc: string; icon: string; percent: number }[] };
const real = (globalThis as { mockLibrary?: { games: Record<string, RealGame>; achievements?: Record<string, RealAchievements> } }).mockLibrary;
if (real) {
  for (const g of games) {
    const r = real.games[g.title];
    if (!r) continue;
    const dir = `D:\\Games\\${r.title.replace(/[:'"]/g, "")}`;
    Object.assign(g, { dir, ...r.game, title: r.title, sortTitle: r.title.toLowerCase().replace(/^the /, ""), steamAppId: r.steamAppId, meta: r.meta });
  }
}

// ?art=steam gives the made-up games real art from Steam's CDN (straight
// from the browser), to judge the layouts with real pictures.
if (mockParams.get("art") === "steam") {
  const ids = [1245620, 413150, 1086940, 620, 1145360, 504230, 1091500, 2358720, 1623730, 292030, 1174180, 271590, 374320, 814380, 105600, 367520, 400, 220, 2050650, 883710, 782330, 379720, 1817070, 1593500, 2215430, 1151640, 990080, 252490, 1966720, 534380, 1716740, 1551360, 2379780, 1794680, 646570, 250900, 1057090, 976730, 1196590, 239140];
  const cdn = "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/";
  games.forEach((g, k) => {
    const id = ids[k % ids.length];
    g.meta = { ...g.meta, cover: `${cdn}${id}/library_600x900_2x.jpg`, hero: `${cdn}${id}/library_hero.jpg`, backdrop: `${cdn}${id}/library_hero_2x.jpg`, logo: `${cdn}${id}/logo.png` };
  });
}

let settings: Settings = {
  folders: ["D:\\Games"],
  autoFolders: true,
  detectExternal: true,
  detectEmulators: true,
  reviewUncertain: true,
  showNotInstalled: false,
  theme: "system",
  bigPictureLayout: (["console", "orbit"] as const).find((l) => l === mockParams.get("layout")) ?? "deck",
  openBigPictureOnController: true,
  startInBigPicture: false,
  sounds: false,
  haptics: true,
  lightbar: true,
  psButton: true,
  glyphs: "auto",
  closeWhilePlaying: true,
  padWhilePlaying: "listen",
  padTranslator: "seaglass",
  hidePadWhilePlaying: true,
  noticeExternal: true,
  showOwned: false,
  ownedGOG: false,
  hiddenSources: [],
  syncSavesBefore: true,
  backupSavesAfter: true,
  syncWait: 60,
  startSyncer: true,
  syncProfile: true,
  sameSettings: true,
  askWhoPlays: false,
  autoUpdate: true,
  noControlAPI: false,
  achievements: true,
  showHiddenAchievements: false,
  // ?welcome=1 shows the first-start welcome.
  welcomed: mockParams.get("welcome") !== "1",
};

let startup: Startup = { on: false, disabledByUser: false };
let updateState: UpdateState = { current: "v1.0.0", status: "idle", progress: 0, page: "https://github.com/ApolloF/Seaglass/releases/latest", checkedAt: 0, failed: false };
const updateListeners = new Set<(s: UpdateState) => void>();
function setUpdate(p: Partial<UpdateState>) {
  updateState = { ...updateState, ...p };
  updateListeners.forEach((cb) => cb(clone(updateState)));
}
// ?update=ready in the mock URL shows a downloaded update.
if (typeof location !== "undefined" && new URLSearchParams(location.search).get("update") === "ready") {
  updateState = { ...updateState, latest: "v1.0.1", status: "ready", progress: 1, notes: "Fixes and polish.", checkedAt: Math.floor(Date.now() / 1000) };
}

const hour = 3600;
function mockSaves(g: Game | undefined): Saves {
  const base = { installed: true, available: true, known: false, folders: [] as Saves["folders"] };
  if (!g) return base;
  const iso = (s: number) => new Date(s * 1000).toISOString();
  const folder = (p: Partial<Saves["folders"][number]>) => ({
    id: g.key, label: g.title, path: "C:\\Users\\you\\AppData\\Roaming\\" + g.title, sync: true, backup: true, state: "idle",
    needBytes: 0, errors: 0, conflicts: 0, exists: true, modified: iso(now - 5 * hour), backedUp: iso(now - 2 * hour), newerOn: "", newerAt: "", ...p,
  });
  switch (partOf(g)) {
    case "Ember Crown":
      return { ...base, known: true, folders: [folder({})] };
    case "Hollow Tide":
      return { ...base, known: true, folders: [folder({ conflicts: 2 })] };
    case "Grimwald":
      return { ...base, known: true, folders: [folder({ newerOn: "DESKTOP-TV", newerAt: iso(now - hour) })] };
    case "Quiet Harbor":
      return { ...base, known: true, folders: [folder({ sync: false, state: "backup-only" })] };
    case "Frostline":
      return { installed: false, available: false, known: false, folders: [] };
  }
  return base;
}

// ---- pretend achievements: one game per state ----

// A coloured badge per achievement (images from the app only, like the real /ach/ icons).
const badge = (seed: number, gray = false) => {
  const h = (seed * 47) % 360;
  const c = gray ? "#5a5f66" : `hsl(${h} 70% 55%)`;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="10" fill="${gray ? "#2a2d31" : `hsl(${h} 45% 22%)`}"/><path d="M20 14h24v8a12 12 0 0 1-24 0z M28 38h8v6h6v6H22v-6h6z" fill="${c}"/></svg>`;
  return "data:image/svg+xml," + encodeURIComponent(svg);
};

const achNames = ["First Steps", "Into the Fire", "Crownless", "Ashen Knight", "No Rest", "Cartographer", "Hoarder", "Untouchable", "Secret Ending", "Completionist", "Old Friend", "Night Owl"];

function achItems(n: number, upTo: number, opts: { names?: boolean; icons?: boolean; rarity?: boolean } = {}): Achievement[] {
  const { names = true, icons = true, rarity = true } = opts;
  const unlocked = Math.min(upTo, n);
  return Array.from({ length: n }, (_, i) => {
    const id = `ACH_${String(i + 1).padStart(2, "0")}`;
    const on = i < unlocked;
    const a: Achievement = { id, name: names ? achNames[i % achNames.length] + (i >= achNames.length ? ` ${Math.floor(i / achNames.length) + 1}` : "") : id, unlocked: on };
    if (names) a.desc = on ? "Done and dusted." : "Something still to do.";
    if (icons) (a.icon = badge(i + 1)), (a.iconGray = i % 3 ? badge(i + 1, true) : "");
    if (rarity) a.percent = Math.max(0.4, 92 / (i + 1));
    if (on) a.unlockedAt = now - (unlocked - i) * 3 * day;
    if (i === n - 2) a.hidden = true;
    if (!on && i === n - 1) (a.progress = 7), (a.max = 20);
    return a;
  });
}

// A real game's achievements, rarest last as Steam lists them: the most
// common ones unlocked, hidden ones without a description (as Steam has them).
function realItems(r: RealAchievements, upTo: number): Achievement[] {
  const unlocked = Math.min(upTo, r.items.length);
  return r.items.map((x, i) => {
    const on = i < unlocked;
    const a: Achievement = { id: `ACH_${i + 1}`, name: x.name, desc: x.desc, icon: x.icon, unlocked: on, percent: x.percent };
    if (!x.desc) a.hidden = true;
    if (on) a.unlockedAt = now - (unlocked - i) * 2 * day;
    return a;
  });
}

const achList = (g: Game, source: string, items: Achievement[], hint = ""): Achievements => ({
  gameId: g.id, source, total: items.length, unlocked: items.filter((a) => a.unlocked).length, items, updatedAt: now, ...(hint ? { hint } : {}),
});

const sessionAchListeners = new Set<(s: SessionAchievements) => void>();
const profileListeners = new Set<(p: Profile) => void>();
// ?accounts=off shows Syncer without accounts.
let profile: Profile =
  mockParams.get("accounts") === "off"
    ? { enabled: false, accounts: [], owner: "shared", installed: true, reachable: true, supported: true, synced: true, backup: true, dismissed: false, dir: "C:\Users\you\AppData\Roaming\Seaglass\Profile" }
    : {
        enabled: true,
        active: "anna",
        accounts: [
          { id: "anna", name: "Anna", color: "#5b8def", active: true },
          { id: "ben", name: "Ben", color: "#e8845c", active: false },
          { id: "kid", name: "Mia", color: "#63c28b", active: false },
        ],
        owner: "anna",
        ownerName: "Anna",
        installed: true,
        reachable: true,
        supported: true,
        synced: true,
        backup: true,
        dismissed: false,
        dir: "C:\Users\you\AppData\Roaming\Seaglass\Profile",
        settingsFrom: "TV-PC",
      };
const extraUnlocks = new Map<number, number>(); // game id → unlocked in pretend sessions
const uplayOn = new Set<number>(); // games whose pretend Uplay ini has Achievements = 1

function mockAchievements(g: Game | undefined): Achievements {
  if (!g) return { gameId: 0, source: "", total: 0, unlocked: 0, items: [], updatedAt: now };
  const more = extraUnlocks.get(g.id) ?? 0;
  // A real game shows its own achievements wherever the scenario has names.
  const realAch = real?.achievements?.[partOf(g)];
  const items = (n: number, unlocked: number, opts: Parameters<typeof achItems>[2] = {}) =>
    realAch && opts.names !== false ? realItems(realAch, unlocked) : achItems(n, unlocked, opts);
  switch (partOf(g)) {
    case "Ember Crown": // full schema, rarity, a hidden one, progress
      return achList(g, "Local", items(40, 12 + more));
    case "Iron Veil": // unlock ids only: no schema, no key
      return achList(g, "Local", achItems(6, 4 + more, { names: false, icons: false, rarity: false }), "Add a Steam Web API key in Settings → Accounts to see names and icons.");
    case "Starfall Protocol": // Epic, not signed in
      return achList(g, "epic", items(24, 0, { rarity: true }), "Sign in to Epic in Settings → Accounts to see your progress.");
    case "Hollow Tide": // everything unlocked
      return achList(g, "steam", items(18, Infinity));
    case "Frostline":
      return achList(g, "", [], "Seaglass can't read achievements from the Xbox app yet.");
    case "Tidebreaker": // Uplay emulator: off in its ini, then on and waiting for a play
      if (g.source !== "installer") break;
      if (uplayOn.has(g.id))
        return achList(g, "Local", [], "Achievements are turned on in the game config. Play the game and they'll show up here; if it still saves none, this card goes away.");
      return {
        ...achList(g, "Local", [], "No achievement file found. Games save achievements only when their ini has Achievements = 1, and some may not save them."),
        fix: "uplay-ini",
      };
  }
  return achList(g, g.source === "steam" ? "steam" : "", items(10, 3 + more));
}

let sgdb = false;
let state: ScanState = { running: false, lastScan: now - 120, tookMs: 940, games: games.length, added: 0, known: 52107 };
const libListeners = new Set<() => void>();
const scanListeners = new Set<(s: ScanState) => void>();

const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const wait = (ms = 60) => new Promise((r) => setTimeout(r, ms));

function update(id: number, fn: (g: Game) => void): Promise<Game> {
  const g = games.find((x) => x.id === id);
  if (!g) return Promise.reject(new Error("game not found"));
  fn(g);
  libListeners.forEach((cb) => cb());
  return Promise.resolve(clone(g));
}

// ---- pretend store accounts ----

let accounts: Accounts = {
  steam: { connected: false, available: true, games: 0, syncing: false },
  gog: { connected: false, available: true, games: 0, syncing: false },
  epic: { connected: false, available: true, games: 0, syncing: false },
  gogSignIn: { connected: false, available: true, games: 0, syncing: false },
};

function addOwned() {
  if (games.some((g) => g.key.startsWith("owned:"))) return;
  const list: [string, number][] = [["Portal 2", 620], ["Hades", 1145360], ["Celeste", 504230]];
  for (const [title, appId] of list) {
    games.push(game({ title, key: "owned:steam:" + appId, installed: false, owned: true, steamAppId: appId, installUri: "steam://install/" + appId, how: "Owned on Steam", matchHow: "Owned on Steam", initial: true, storePlaytime: appId === 620 ? 20 * 3600 : 0 }));
  }
  libListeners.forEach((cb) => cb());
}

const padListeners = new Set<(a: string, repeat: boolean) => void>();

// ---- a pretend game session ----

let session: Session = { id: 0, gameId: 0, title: "", phase: "", route: "", before: [], after: [], seconds: 0 };
const sessionListeners = new Set<(s: Session) => void>();
let skipStep = "";
let answerWith: ((o: string) => void) | null = null;
// Like the Go side, a session remembers the mode it was started from, so big
// picture shows its launch sequence.
let uiMode: "desktop" | "bigpicture" = "desktop";

function setSession(p: Partial<Session>) {
  session = { ...session, ...p };
  sessionListeners.forEach((cb) => cb(clone(session)));
}

// ?controller=ready|hidden|restart|missing sets how Seaglass's Xbox controller starts.
const NO_DRIVERS: ControllerStatus = { viGEm: false, hidHide: false, hidHideActive: false, canHide: false, restart: false, hidden: false };
const READY: ControllerStatus = { viGEm: true, viGEmVersion: "1.22.0", hidHide: true, hidHideVersion: "1.5.230", hidHideActive: true, canHide: true, restart: false, hidden: false };
let controllerStatus: ControllerStatus =
  mockParams.get("controller") === "ready"
    ? READY
    : mockParams.get("controller") === "hidden"
      ? { ...READY, hidden: true }
      : mockParams.get("controller") === "restart"
        ? { ...NO_DRIVERS, restart: true }
        : NO_DRIVERS;

async function runMockSession(g: Game) {
  const steam = g.padMode === "steam" && !g.launchUri;
  const xboxMode = g.padMode === "xbox" && !g.launchUri;
  const bridge = xboxMode && controllerStatus.viGEm;
  const xboxStep = (status: StepState["status"], detail = ""): StepState[] => [{ id: "controller", label: "Xbox controller", status, detail }];
  setSession({
    id: session.id + 1, gameId: g.id, title: g.customTitle || g.title, phase: "preparing", from: uiMode,
    route: "", before: steam ? [{ id: "steamInput", label: "Steam Input", status: "running" }] : xboxMode ? xboxStep("running") : [],
    after: [], seconds: 0, startedAt: 0, error: "", note: "", question: undefined,
  });
  const id = session.id;
  if (steam) {
    const answer = await new Promise<string>((resolve) => {
      answerWith = resolve;
      setSession({ question: { id: 1, text: `Steam needs to restart once to add ${session.title} for Steam Input.`, options: [
        { id: "restart", label: "Restart Steam" }, { id: "direct", label: "Start without Steam Input" }, { id: "cancel", label: "Cancel" },
      ] } });
    });
    answerWith = null;
    setSession({ question: undefined });
    if (answer === "cancel") return setSession({ phase: "cancelled", before: [{ id: "steamInput", label: "Steam Input", status: "skipped" }] });
    setSession({ before: [{ id: "steamInput", label: "Steam Input", status: "running", detail: answer === "restart" ? "Closing Steam…" : "" }] });
    await wait(skipStep ? 0 : 1400);
    setSession({ before: [{ id: "steamInput", label: "Steam Input", status: "done", detail: answer === "restart" ? "Added to Steam" : "Starting without Steam Input" }] });
  }
  if (xboxMode) {
    await wait(skipStep ? 0 : 900);
    setSession({
      before: bridge
        ? xboxStep("done", "Your controller works as an Xbox controller in this game.")
        : xboxStep("skipped", "Set up Seaglass's Xbox controller in Settings to play this game with your controller."),
    });
  }
  const cur = () => session; // read fresh after each await
  if (cur().id !== id || cur().phase !== "preparing") return;
  setSession({ phase: "starting", route: steam ? "steamInput" : bridge ? "bridge" : g.launchUri ? "store" : "direct" });
  await update(g.id, (x) => (x.lastPlayed = Math.floor(Date.now() / 1000)));
  await wait(1800);
  if (cur().id !== id || cur().phase !== "starting") return;
  setSession({ phase: "running", startedAt: Math.floor(Date.now() / 1000) });
  const t = setInterval(() => {
    if (session.id !== id || session.phase !== "running") return clearInterval(t);
    setSession({ seconds: session.seconds + 1 });
  }, 1000);
}

export const mockApi: Api = {
  async games() {
    await wait();
    return clone(games);
  },
  async scanState() {
    return clone(state);
  },
  async rescan() {
    state = { ...state, running: true };
    scanListeners.forEach((cb) => cb(clone(state)));
    await wait(1200);
    state = { ...state, running: false, lastScan: Math.floor(Date.now() / 1000) };
    scanListeners.forEach((cb) => cb(clone(state)));
    libListeners.forEach((cb) => cb());
  },
  setFavorite: (id, on) => update(id, (g) => (g.favorite = on)),
  setHidden: (id, on) => update(id, (g) => (g.hidden = on)),
  setPadMode: (id, mode) => update(id, (g) => (g.padMode = mode === "auto" ? "" : mode)),
  rename: (id, t) => update(id, (g) => (g.customTitle = t.trim())),
  confirmMatch: (id) => update(id, (g) => ((g.confirmed = true), (g.needsReview = false))),
  chooseExe: (id) => update(id, (g) => ((g.exe = g.dir + "\\Game.exe"), (g.args = ""), (g.quitArgs = ""), (g.userArgs = false), (g.userExe = true))),
  async pickProgram() {
    return "C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe";
  },
  setLaunch: (id, exe, args, quitArgs) =>
    update(id, (g) => {
      if (exe && exe !== g.exe) (g.exe = exe), (g.userExe = true);
      (g.args = args.trim()), (g.quitArgs = quitArgs.trim()), (g.userArgs = true);
    }),
  resetLaunch: (id) =>
    update(id, (g) => {
      g.userExe = false;
      g.userArgs = false;
      g.quitArgs = "";
      if (g.console) (g.exe = g.console.exe), (g.args = g.console.args), (g.workDir = g.console.emuDir);
    }),
  async openFolder() {},
  async install() {},
  async metaState(): Promise<MetaState> {
    return { running: false, done: 0, total: 0 };
  },
  async refreshMetadata() {},
  async searchSteam(q) {
    await wait(300);
    return [
      { appId: 757310, name: "Sable", image: "" },
      { appId: 717850, name: `${q} Deluxe Edition`, image: "" },
      { appId: 941900, name: `${q} Soundtrack`, image: "" },
    ];
  },
  async artChoices(id, kind) {
    await wait(700);
    const key = { cover: "cover", backdrop: "backdrop", hero: "hero", logo: "logo" } as const;
    const seen = new Set<string>();
    const out = [];
    const cur = games.find((x) => x.id === id)?.meta?.[key[kind]];
    if (cur) (seen.add(cur), out.push({ art: cur, source: "Current", width: 0, height: 0 }));
    for (const x of games) {
      const a = x.meta?.[key[kind]];
      if (a && !seen.has(a) && out.length < 9) (seen.add(a), out.push({ art: a, source: x.title, width: 0, height: 0 }));
    }
    return out;
  },
  setArt: (id, kind, art) => update(id, (g) => (g.meta = { ...g.meta, [kind]: art, artOverrides: [...(g.meta?.artOverrides ?? []), kind] })),
  setCollections: (id, names) => update(id, (g) => (g.collections = [...new Set(names.map((n) => n.trim()).filter(Boolean))])),
  async renameCollection(old, name) {
    for (const g of games)
      if (g.collections?.some((c) => c.toLowerCase() === old.toLowerCase())) {
        g.collections = g.collections.map((c) => (c.toLowerCase() === old.toLowerCase() ? name : c)).filter(Boolean);
      }
    libListeners.forEach((cb) => cb());
  },
  setMatch: (id, appId, name) => update(id, (g) => ((g.steamAppId = appId), (g.title = name), (g.confirmed = true), (g.needsReview = false), (g.matchHow = "Chosen by you"), (g.confidence = 100))),

  async settings() {
    return clone(settings);
  },
  async saveSettings(s) {
    settings = clone(s);
    return clone(settings);
  },
  onSettingsChanged() {
    return () => {};
  },
  async addFolder() {
    settings = { ...settings, folders: [...settings.folders, "E:\\More Games"] };
    return clone(settings);
  },
  async removeFolder(p) {
    settings = { ...settings, folders: settings.folders.filter((f) => f !== p) };
    return clone(settings);
  },
  async autoFolders() {
    return ["C:\\Program Files (x86)\\Games", "D:\\Games"];
  },
  async info(): Promise<AppInfo> {
    return { version: "mock", dataDir: "C:\\Users\\you\\AppData\\Roaming\\Seaglass", logFile: "seaglass.log", crashedLastTime: false };
  },
  async openLog() {},
  async copyDiagnostics() {
    await navigator.clipboard?.writeText("Seaglass diagnostics (mock)").catch(() => {});
  },
  async reportProblem() {},
  reportUIError(m) {
    console.warn("interface error:", m);
  },
  async hasSteamGridDBKey() {
    return sgdb;
  },
  async setSteamGridDBKey(k) {
    sgdb = !!k;
  },
  async startWithWindows() {
    return clone(startup);
  },
  async setStartWithWindows(on) {
    startup = { ...startup, on };
    return clone(startup);
  },
  updates: {
    async state() {
      return clone(updateState);
    },
    check() {
      if (updateState.status === "downloading" || updateState.status === "checking") return;
      setUpdate({ status: "checking", error: undefined });
      setTimeout(() => {
        setUpdate({ status: "downloading", latest: "v1.0.1", notes: "Fixes and polish.", progress: 0, checkedAt: Math.floor(Date.now() / 1000) });
        let p = 0;
        const t = setInterval(() => {
          p = Math.min(1, p + 0.2);
          setUpdate({ progress: p });
          if (p >= 1) {
            clearInterval(t);
            setUpdate({ status: "ready" });
          }
        }, 300);
      }, 700);
    },
    async install() {
      await wait(400);
      location.reload();
    },
    async openReleasePage() {},
    onState(cb) {
      updateListeners.add(cb);
      return () => updateListeners.delete(cb);
    },
  },

  onLibraryChanged(cb) {
    libListeners.add(cb);
    return () => libListeners.delete(cb);
  },
  onGamesUpdated() {
    return () => {};
  },
  onScanState(cb) {
    scanListeners.add(cb);
    return () => scanListeners.delete(cb);
  },
  onMetaState() {
    return () => {};
  },
  controller: {
    async status() {
      return clone(controllerStatus);
    },
    async setUp() {
      await wait(1500);
      controllerStatus = READY;
      return clone(controllerStatus);
    },
    async unhide() {
      controllerStatus = { ...controllerStatus, hidden: false };
      return clone(controllerStatus);
    },
  },

  saves: {
    async get(id) {
      await wait(250);
      return mockSaves(games.find((g) => g.id === id));
    },
    async openSyncer() {},
    async installSyncer() {
      await new Promise((r) => setTimeout(r, 1500));
    },
    async syncerProject() {},
    async syncer(start) {
      await wait(start ? 900 : 200);
      // ?syncer=missing|old|off shows the other states.
      const mode = mockParams.get("syncer");
      const at = Math.floor(Date.now() / 1000);
      if (mode === "missing") return { installed: false, outdated: false, connected: false, running: false, syncing: false, paused: false, backingUp: false, games: 0, conflicts: 0, checkedAt: at };
      if (mode === "old") return { installed: true, version: "0.9.2", outdated: true, connected: false, running: false, error: "Syncer needs an update (version 0.11.0 or newer)", syncing: false, paused: false, backingUp: false, games: 0, conflicts: 0, checkedAt: at };
      if (mode === "off" && !start) return { installed: true, version: "0.12.0", outdated: false, connected: false, running: false, syncing: false, paused: false, backingUp: false, games: 0, conflicts: 0, checkedAt: at };
      return { installed: true, version: "0.12.0", outdated: false, connected: true, running: true, syncing: true, paused: false, backingUp: false, lastBackup: at - 2 * hour, games: 42, conflicts: 1, checkedAt: at };
    },
  },
  profile: {
    async get() {
      return clone(profile);
    },
    async switch(id) {
      await wait(900);
      const a = profile.accounts.find((x) => x.id === id);
      if (!a) throw new Error("unknown account");
      profile = { ...profile, active: id, owner: id, ownerName: a.name, accounts: profile.accounts.map((x) => ({ ...x, active: x.id === id })) };
      profileListeners.forEach((cb) => cb(clone(profile)));
      return clone(profile);
    },
    onChange(cb) {
      profileListeners.add(cb);
      return () => profileListeners.delete(cb);
    },
  },
  achievements: {
    async get(id) {
      await wait(200);
      return clone(mockAchievements(games.find((g) => g.id === id)));
    },
    async enableUplay(id) {
      await wait(300);
      uplayOn.add(id);
      return clone(mockAchievements(games.find((g) => g.id === id)));
    },
    onSession(cb) {
      sessionAchListeners.add(cb);
      return () => sessionAchListeners.delete(cb);
    },
  },
  accounts: {
    async get() {
      return clone(accounts);
    },
    sync() {},
    async setSteamKey(k) {
      await wait(600);
      if (k && !/^[0-9A-Fa-f]{32}$/.test(k)) throw new Error("that doesn't look like a Steam Web API key (32 letters and digits)");
      accounts = { ...accounts, steam: { ...accounts.steam, connected: !!k, games: k ? 214 : 0, synced: k ? Math.floor(Date.now() / 1000) : 0 } };
      if (k) addOwned();
      return clone(accounts);
    },
    async openSteamKeyPage() {},
    async setGOG(on) {
      accounts = { ...accounts, gog: { ...accounts.gog, connected: on, games: on ? 31 : 0 } };
      return clone(accounts);
    },
    async openEpicSignIn() {},
    async epicSignIn(p) {
      await wait(600);
      if (!/[0-9a-f]{32}/.test(p)) throw new Error("paste the authorizationCode the Epic page showed after signing in");
      accounts = { ...accounts, epic: { ...accounts.epic, connected: true, name: "Player One", games: 87 } };
      return clone(accounts);
    },
    async epicSignOut() {
      accounts = { ...accounts, epic: { connected: false, available: true, games: 0, syncing: false } };
      return clone(accounts);
    },
    async openGOGSignIn() {},
    async gogSignIn(p) {
      await wait(600);
      if (!/code=|^[A-Za-z0-9_-]{20,}$/.test(p.trim())) throw new Error("paste the address the GOG page ended on after signing in (it has code= in it)");
      accounts = { ...accounts, gogSignIn: { ...accounts.gogSignIn, connected: true } };
      return clone(accounts);
    },
    async gogSignOut() {
      accounts = { ...accounts, gogSignIn: { connected: false, available: true, games: 0, syncing: false } };
      return clone(accounts);
    },
    onChange() {
      return () => {};
    },
  },
  launch: {
    async play(id) {
      const g = games.find((x) => x.id === id);
      if (!g) throw new Error("game not found");
      if (sessionActive(session)) throw new Error(`${session.title} is still running`);
      runMockSession(g);
    },
    async session() {
      return clone(session);
    },
    skip(id) {
      skipStep = id;
    },
    answer(_q, option) {
      answerWith?.(option);
    },
    cancel() {
      if (session.phase === "preparing" || session.phase === "starting") setSession({ phase: "cancelled", question: undefined });
    },
    async quitGame() {
      if (session.phase !== "running") throw new Error("no game is running");
      setSession({ phase: "finishing", after: [{ id: "savesAfter", label: "Back up saves", status: "running", detail: "Backing up…" }] });
      await wait(1500);
      setSession({ phase: "ended", after: [{ id: "savesAfter", label: "Back up saves", status: "done", detail: "Backed up" }] });
      // A pretend session unlocks two achievements, told a moment after the game exits.
      const g = games.find((x) => x.id === session.gameId);
      if (g) {
        const before = mockAchievements(g);
        extraUnlocks.set(g.id, (extraUnlocks.get(g.id) ?? 0) + 2);
        const was = new Set(before.items.filter((a) => a.unlocked).map((a) => a.id));
        const fresh = mockAchievements(g).items.filter((a) => a.unlocked && !was.has(a.id)).map((a) => ({ ...a, unlockedAt: Math.floor(Date.now() / 1000) }));
        if (fresh.length) setTimeout(() => sessionAchListeners.forEach((cb) => cb(clone({ gameId: g.id, title: session.title, unlocked: fresh }))), 1200);
      }
    },
    setUIMode(mode) {
      uiMode = mode;
    },
    closeOverlay() {},
    openMain() {},
    onSession(cb) {
      sessionListeners.add(cb);
      return () => sessionListeners.delete(cb);
    },
    onOverlayAction() {
      return () => {};
    },
    onUIMode() {
      return () => {};
    },
  },
  window: { minimise() {}, toggleMaximise() {}, close() {}, fullscreen() {} },
  pad: {
    async state() {
      return { connected: true, name: "DualSense Wireless Controller", kind: "playstation", dualSense: true, battery: 82, wireless: true };
    },
    rumble() {},
    setLight() {},
    testInput() {},
    onRaw(cb) {
      // window.mockRaw(buttons, axes) shows a controller state on the test screen.
      (window as unknown as { mockRaw: (b: number, a?: number[]) => void }).mockRaw = (b, a = [0, 0, 0, 0, 0, 0]) => cb({ buttons: b, axes: a });
      return () => {};
    },
    onAction(cb) {
      // window.mockPad("down") presses a controller button, for trying things out.
      padListeners.add(cb);
      (window as unknown as { mockPad: (a: string, repeat?: boolean) => void }).mockPad = (a, repeat = false) => padListeners.forEach((f) => f(a, repeat));
      return () => padListeners.delete(cb);
    },
    onState(cb) {
      // window.mockPadState({ slow: true }) changes the controller state, for trying things out.
      (window as unknown as { mockPadState: (s: Partial<PadState>) => void }).mockPadState = (s) =>
        cb({ connected: true, name: "DualSense Wireless Controller", kind: "playstation", dualSense: true, battery: 82, wireless: true, ...s });
      return () => {};
    },
  },
};
