<p align="center"><img src="assets/logo.png" alt="Hexolium logo" width="180"></p>

<h1 align="center">Hexolium</h1>

<p align="center">Free and open source trainer for singleplayer games on Windows and Linux.</p>

Hexolium is developed by CheatersUnited. It applies community-made cheats to running games. There are no paid features. Multiplayer and competitive games are not supported, and games with a detected anti-cheat are refused.

> [!NOTE]
> Hexolium is in early development. The engine and a command line tool exist, the user interface does not yet.

## How it works

- **Catalyst** is the engine. It finds code by byte signatures, follows pointers, sets or freezes values and applies byte patches. Patches are reverted when Hexolium disconnects.
- **hexolium-agent.exe** runs Catalyst next to the game. On Linux it is started inside the same Proton container and prefix as the game.
- **Cheat definitions** contain data only and no scripts or libraries. Game builds are identified by the SHA-256 hash of the executable.

Native Linux games are not supported yet.

## Development

Building requires Go 1.27 and Make.

| Command | Purpose |
| --- | --- |
| `make build` | Build the agent and the command line tool into `dist/` |
| `make test` | Run the unit tests |
| `make test-proton` | Run the engine against test programs inside Proton |

`make test-proton` also requires MinGW-w64, Steam, Proton 10.0 and the Steam Linux Runtime 3.0 (sniper). Set `STEAM_ROOT`, `PROTON_PATH` or `STEAM_RUNTIME_PATH` to use other locations.

To try a definition against a running game:

```sh
dist/catalyst examples/batman-arkham-city.json
```

To search a running game for values and the code that changes them:

```sh
dist/catalyst -game game.exe
```

`search` and `next` narrow down a value, `watch` lists the instructions that write to an address.

## License

[GPL-3.0](LICENSE)
