<p align="center"><img src="assets/logo.png" alt="Hexolium logo" width="180"></p>

<h1 align="center">Hexolium</h1>

<p align="center"><strong>Power to the players. Credit to the creators.</strong></p>

<p align="center">Free and open source trainer for singleplayer games on Windows and Linux.</p>

Hexolium is developed by CheatersUnited. It applies community-made cheats to running games. There are no paid features. Multiplayer and competitive games are not supported, and games with a detected anti-cheat are refused.

> [!NOTE]
> Hexolium is a beta. So far, it was tested with few real games.

## Installation

Download the [latest release](https://github.com/CheatersUnited/Hexolium/releases/latest). The website [hexolium.xyz](https://hexolium.xyz) lists all games with cheats.

| System | File |
| --- | --- |
| Windows | `hexolium-windows-amd64-setup.exe`, or `hexolium-windows-amd64.zip` without installation |
| Ubuntu, Debian | `hexolium-linux-amd64.deb` |
| Fedora | `hexolium-linux-amd64.rpm` |
| Arch Linux | `hexolium-linux-amd64.pkg.tar.zst` |
| Other Linux systems | `hexolium-linux-amd64.tar.gz`, requires GTK 4 and WebKitGTK 6.0 |

## How it works

- **Catalyst** is the engine. It finds code by byte signatures, follows pointers, sets or freezes values and applies byte patches. Patches are reverted when Hexolium disconnects.
- **The agent** runs Catalyst next to the game. For Windows games on Linux, `hexolium-agent.exe` is started inside the same Proton container and prefix as the game. Native Linux games use the Linux version of the agent.
- **Cheat definitions** contain data only and no scripts or libraries. Game builds are identified by the SHA-256 hash of the executable.

## Native Linux games

Native Linux games from Steam are supported on x86. Their cheats are separate from those for the Windows version, because the two programs have nothing in common. A definition belongs to Windows if the name of its executable ends with `.exe`, and to Linux otherwise. If a game is installed as a Linux version without cheats, you can force the use of Proton in Steam and use the cheats for Windows.

Most distributions forbid programs to access the memory of other programs. Hexolium therefore asks once for the administrator password and gives the capability `cap_sys_ptrace` to the agent in `~/.local/share/hexolium/agent`, not to the app itself. The agent only opens games that belong to you and are located in a Steam library, so it cannot be used to read your browser or password manager. An update that changes the agent asks again. To take the permission back, delete the folder.

## Usage

Start Hexolium and then your game. Hexolium connects on its own and shows the available cheats. Hotkeys work while the game is running. On Linux they require the game to run through X11 or XWayland, which is the default for Proton and most native games.

Several creators can offer cheats for the same game. Choose whose cheats you want to use above the cheat list. You can also merge the cheats of several creators into one list. If a name appears more than once, only the cheat of the creator who comes first is used. The star prefers a creator in every game you have not decided for yourself. You do not need an account, and favorites, choices, values and hotkeys never leave your computer.

Cheats with a check mark were verified by a moderator. Unverified cheats are hidden until you allow them in the settings.

Settings are stored in `hexolium/settings.json` inside your configuration folder. Your own cheats are stored in `hexolium/cheats` next to it.

## Creating cheats

1. Choose a game and press "Create your own cheats", or open "Create cheats" and pick a running game.
2. Search for the number the game shows, change it in the game and search again until only a few places are left. A wrong step can be undone. Bars without a number can be found by telling Hexolium whether they went up or down.
3. Turn the place into a cheat. Hexolium looks for a way to the value that does not depend on the current start of the game, or lists the instructions that change the value so that you can switch one off.
4. Try the cheat, restart the game and enter the number it shows. Hexolium drops every way that only worked by chance.
5. Sign in with GitHub or Discord and publish.

A value can be held, written once, increased by a number or only be kept from falling below or rising above a limit. Several cheats can be combined into one switch once they were checked after a restart.

"Use Cheat Engine" takes over work from Cheat Engine:

- Addresses such as `game.exe+1A2B3C` with their pointer offsets, and the current address of a found value. Hexolium looks for a signature that leads there. Without one, the cheat is bound to the tested version of the file and refuses to run with any other.
- `.CT` tables. Values, pointers and scripts that only replace bytes are imported. Lua and scripts that inject their own code are not supported.

Signatures, offsets, pointers and patches can also be entered by hand. The search does not find values that a game stores encrypted or calculates on demand.

## AI assistants

An assistant can search values and create cheats with you through the Model Context Protocol. Switch on "Access for AI assistants" in the settings and copy the command for Claude Code or the configuration for another program that supports MCP over HTTP.

The access is off by default, only reachable from your own computer and protected by a key. Switching it off makes the key invalid. An assistant can change the memory of the game that is open in the editor. It cannot publish or delete cheats.

## Development

Building requires Go 1.27, Make, Node.js with pnpm and the Wails v3 command line tool. Linux also needs the development files of GTK 4 and WebKitGTK 6.0.

| Command | Purpose |
| --- | --- |
| `make build` | Build the app, the agent and the command line tool into `dist/` |
| `make tools` | Build only the agent and the command line tool |
| `make test` | Run the unit tests |
| `make test-native` | Run the engine against native Linux test programs |
| `make test-proton` | Run the engine against test programs inside Proton |

Both engine tests require MinGW-w64 and a GCC that can build 32-bit programs. `make test-proton` also requires Steam, Proton 10.0 and the Steam Linux Runtime 3.0 (sniper). Set `STEAM_ROOT`, `PROTON_PATH` or `STEAM_RUNTIME_PATH` to use other locations.

To try a definition against a running game:

```sh
dist/catalyst ~/.config/hexolium/cheats/game.json
```

To search a running game for values and the code that changes them:

```sh
dist/catalyst -game game.exe
```

`search` and `next` narrow down a value, `watch` lists the instructions that write to an address and `paths` lists lasting ways to it.

The online catalog comes from [Nucleus](https://github.com/CheatersUnited/Nucleus). Releases use `https://api.hexolium.xyz`. Development versions use no server unless the environment variable `HEXOLIUM_SERVER` is set, for example to `http://127.0.0.1:8080`. The address of a release is set with `-ldflags "-X main.serverAddress=<address>"`.

## Releases

Updates are signed. Create the key pair once with `wails3 updater genkey`, commit the public key as `packaging/update.pub` and keep the private key outside of this repository. If the private key is lost, installed versions no longer accept updates.

1. Push a tag such as `v1.0.0`. GitHub Actions runs the tests, builds all packages, signs the update and creates a draft of the release. The private key comes from the secret `HEXOLIUM_UPDATER_PRIVATE_KEY`.
2. Test the packages from the draft and publish it. Installed versions receive the update from then on. Do not mark it as a pre-release, because the updater only looks for the latest regular release.

`make release-container VERSION=1.0.0` builds the same packages in Docker into `dist/release/`. `make release-sign VERSION=1.0.0 UPDATE_PRIVATE_KEY=<file>` creates the signed `manifest.json` and `checksums.txt`.

Hexolium replaces itself if it was installed with the Windows setup or unpacked from an archive. Versions from a Linux package open the download page instead.

## License

[GPL-3.0](LICENSE)
