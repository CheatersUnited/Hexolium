<p align="center"><img src="assets/logo.png" alt="Hexolium logo" width="180"></p>

<h1 align="center">Hexolium</h1>

<p align="center">Free and open source trainer for singleplayer games on Windows and Linux.</p>

Hexolium is developed by CheatersUnited. It applies community-made cheats to running games. There are no paid features. Multiplayer and competitive games are not supported, and games with a detected anti-cheat are refused.

> [!NOTE]
> Hexolium is in early development. Cheats are bundled with the app until the online database is ready.

## How it works

- **Catalyst** is the engine. It finds code by byte signatures, follows pointers, sets or freezes values and applies byte patches. Patches are reverted when Hexolium disconnects.
- **hexolium-agent.exe** runs Catalyst next to the game. On Linux it is started inside the same Proton container and prefix as the game.
- **Cheat definitions** contain data only and no scripts or libraries. Game builds are identified by the SHA-256 hash of the executable.

Native Linux games are not supported yet.

## Usage

Start `dist/hexolium` and then your game. Hexolium connects on its own and shows the available cheats. Hotkeys work while the game is running. On Linux they require the game to run through X11 or XWayland, which is the default for Proton.

Settings are stored in `hexolium/settings.json` inside your configuration folder. Additional cheat definitions can be placed in `hexolium/cheats` next to it.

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

`search` and `next` narrow down a value, `watch` lists the instructions that write to an address.

## License

[GPL-3.0](LICENSE)
