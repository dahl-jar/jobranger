# cli

C# CLI. Needs the .NET 10 SDK. Like the relay commands, these run from `dotnet/`. Restore, format and build are in [CONTRIBUTING](../../CONTRIBUTING.md#net).

```bash
# Linux only
dotnet test --project cli/tests/Jobranger.Cli.Tests -c Release --no-build

# the same tests in a Linux container, for macOS
bash cli/scripts/container/test_in_container.sh

# one self-contained file for linux-x64
dotnet publish cli/src/Jobranger.Cli -c Release -r linux-x64

# image build and smoke run
bash cli/deploy/build_image.sh cli/src/Jobranger.Cli/bin/Release/net10.0/linux-x64/publish/jobranger jobranger-cli
docker run --rm --platform linux/amd64 jobranger-cli --version

dotnet tool restore
(cd cli && dotnet stryker)
```

The published file unpacks its native libraries on first run into `DOTNET_BUNDLE_EXTRACT_BASE_DIR`, or into `$HOME/.net` when the variable is unset. The image sets it to a 0700 folder under the state dir.

The test project points `HOME`, the `XDG_*` dirs and the `JOBRANGER_*` dirs at a temp folder and clears proxy variables and every other `JOBRANGER_*` variable.

The test suite needs Linux, because `UnixFiles` calls `libc.so.6` with Linux flag values. On macOS, run it with `cli/scripts/container/test_in_container.sh`. `FileLock` takes a `flock` on the lock file, and `PrivateFile.OpenRead` reads the file type through the runtime's `SystemNative_FStat`.

`ArchitectureTests` checks the folder rules on the built assembly. Infrastructure folders use no feature, leaf features use infrastructure only, orchestration features and `Commands/` reach another feature through its entry type, and orchestration features call each other along the allowed edges only. Each rule also runs over the seed types in `ArchitectureSeeds/Broken`, which break it once, and `ArchitectureSeeds/Sound`, which pass every rule.

## docker

There is no macOS build. On macOS, run the image `ghcr.io/dahl-jar/jobranger/cli` with Docker Desktop. On Linux, install the archive with `install.sh`.

On Apple Silicon, turn on `Use Rosetta for x86_64/amd64 emulation on Apple Silicon` in the Docker Desktop settings, under General. The image is built for amd64. Without Rosetta, Docker Desktop uses QEMU, and .NET does not run under QEMU.

```bash
mkdir -p "$HOME/.config/jobranger"
docker run --rm -it --platform linux/amd64 \
  -v "$HOME/.config/jobranger:/home/app/.config/jobranger" \
  -v jobranger:/home/app/.local \
  -e LANG \
  ghcr.io/dahl-jar/jobranger/cli init
```

Replace `init` with `run`, `pair`, `report` or any other command. The prompts need `-it`. With `-e LANG`, the CLI uses the host language. With `LANG` unset on the host, it uses English, unless `config.yaml` sets the language.

- Config: `config.yaml`, `profile.yaml`, `context.yaml` and `guidance.md` are in `~/.config/jobranger` on the host.
- Secrets: the image has no keyring, and `init` saves the API keys to `secrets.json` in the same folder. Keys in environment variables, such as `-e ANTHROPIC_API_KEY`, also work.
- Data and state: the database, logs, the run and pair locks and the folder where the CLI unpacks its native libraries are in the `jobranger` volume. The lock files of `secrets.json` and `link.json` stay next to those files in `~/.config/jobranger`.
- Editor: the image has no editor, and `config edit`, `guidance edit` and `about edit` stop with an error. Edit the files in `~/.config/jobranger` on the host.
- Updates: `docker pull ghcr.io/dahl-jar/jobranger/cli`.
- Ollama: from the container, Ollama on the Mac is at `http://host.docker.internal:11434`. Enter that URL when `init` asks for the Ollama URL.

Messages from the CLI name paths inside the container: `/home/app/.config/jobranger` is `~/.config/jobranger` on the host, and `/home/app/.local` is the `jobranger` volume.

On macOS, `install.sh` stops with a message that links to this section.

To keep the database of the macOS build, run the command above once, then copy the database into the volume:

```bash
docker run --rm \
  -v "$HOME/Library/Application Support/jobranger:/old:ro" \
  -v jobranger:/data \
  alpine sh -c 'mkdir -p /data/share/jobranger && cp /old/jobranger.db* /data/share/jobranger/ && chown -R 1654:1654 /data/share'
```

The container cannot read the macOS Keychain. Run `init` again to enter the keys. If you paired the website on the macOS build, run `unpair`, then `pair`.
