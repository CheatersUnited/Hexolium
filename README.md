<p align="center"><img src="assets/logo.png" alt="Hexolium logo" width="180"></p>

<h1 align="center">Hexolium</h1>

<p align="center"><strong>Power to the players. Credit to the creators.</strong></p>

<p align="center">Free and open source trainer for singleplayer games on Windows and Linux.</p>

Hexolium is developed by CheatersUnited. It applies community-made cheats to running games. There are no paid features. Multiplayer and competitive games are not supported, and games with a detected anti-cheat are refused.

> [!NOTE]
> Hexolium is in early development. There is no public server yet, so only the bundled cheats are available.

## How it works

- **Catalyst** is the engine. It finds code by byte signatures, follows pointers, sets or freezes values and applies byte patches. Patches are reverted when Hexolium disconnects.
- **hexolium-agent.exe** runs Catalyst next to the game. On Linux it is started inside the same Proton container and prefix as the game.
- **Cheat definitions** contain data only and no scripts or libraries. Game builds are identified by the SHA-256 hash of the executable.

Native Linux games are not supported yet.

## Usage

Start `dist/hexolium` and then your game. Hexolium connects on its own and shows the available cheats. Hotkeys work while the game is running. On Linux they require the game to run through X11 or XWayland, which is the default for Proton.

Several creators can offer cheats for the same game. Choose whose cheats you want to use above the cheat list. You can also merge the cheats of several creators into one list. If a name appears more than once, only the cheat of the creator who comes first is used. The star prefers a creator in every game you have not decided for yourself. You do not need an account, and favorites, choices, values and hotkeys never leave your computer.

Cheats with a check mark were verified by a moderator. Unverified cheats are hidden until you allow them in the settings.

Settings are stored in `hexolium/settings.json` inside your configuration folder. Your own cheats are stored in `hexolium/cheats` next to it.

## Creating cheats

1. Choose a game and press "Create your own cheats", or open "Create cheats" and pick a running game.
2. Search for the number the game shows, change it in the game and search again until only a few places are left. Bars without a number can be found by telling Hexolium whether they went up or down.
3. Turn the place into a cheat. Hexolium looks for a way to the value that does not depend on the current start of the game, or lists the instructions that change the value so that you can switch one off.
4. Try the cheat, restart the game and enter the number it shows. Hexolium drops every way that only worked by chance.
5. Sign in with GitHub or Discord and publish.

"Use Cheat Engine" takes over work from Cheat Engine:

- Addresses such as `game.exe+1A2B3C` with their pointer offsets, and the current address of a found value. Hexolium looks for a signature that leads there. Without one, the cheat is bound to the tested version of the file and refuses to run with any other.
- `.CT` tables. Values, pointers and scripts that only replace bytes are imported. Lua and scripts that inject their own code are not supported.

Signatures, offsets, pointers and patches can also be entered by hand. The search does not find values that a game stores encrypted or calculates on demand.

## Development

Building requires Go 1.27, Make, Node.js with pnpm and the Wails v3 command line tool. Linux also needs the development files of GTK 4 and WebKitGTK 6.0.

| Command | Purpose |
| --- | --- |
| `make build` | Build the app, the agent and the command line tool into `dist/` |
| `make tools` | Build only the agent and the command line tool |
| `make test` | Run the unit tests |
| `make test-proton` | Run the engine against test programs inside Proton |

`make test-proton` also requires MinGW-w64, Steam, Proton 10.0 and the Steam Linux Runtime 3.0 (sniper). Set `STEAM_ROOT`, `PROTON_PATH` or `STEAM_RUNTIME_PATH` to use other locations.

To try a definition against a running game:

```sh
dist/catalyst cheats/batman-arkham-city.json
```

To search a running game for values and the code that changes them:

```sh
dist/catalyst -game game.exe
```

`search` and `next` narrow down a value, `watch` lists the instructions that write to an address and `paths` lists lasting ways to it.

The online catalog comes from [Nucleus](https://github.com/CheatersUnited/Nucleus). Set the environment variable `HEXOLIUM_SERVER` to use a server during development, for example `http://127.0.0.1:8080`. Releases set it with `-ldflags "-X main.serverAddress=<address>"`.

## License

[GPL-3.0](LICENSE)
