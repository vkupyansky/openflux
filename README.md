[![Русский](https://img.shields.io/badge/%D0%A0%D1%83%D1%81%D1%81%D0%BA%D0%B8%D0%B9-181717?style=for-the-badge)](README.ru.md)

# OpenFlux build patches

Build the OpenFlux v0.17.1 Linux server and Apple silicon client from an exact upstream snapshot and the patch set used for this build. The patches cover session recovery, stripe accounting, test cleanup, and network binding on macOS.

## Build

Install Go 1.27.3, Python 3, curl, tar, patch, and shasum. The script downloads the pinned [upstream source](https://github.com/OpenFluxTeam/OpenFlux/tree/f492a1a33b7581ad8f88118f97e0b866adda3cdc), checks file and patch hashes, and builds in a temporary directory. The first build may fetch Go dependencies using the upstream lock files.

```sh
sh build.sh check
sh build.sh linux-amd64 ./openflux-linux-amd64
```

On a Mac with Apple silicon:

```sh
sh build.sh mac ./openflux-mac
```

Build outputs are executables. Use [upstream configuration documentation](https://github.com/OpenFluxTeam/OpenFlux/tree/f492a1a33b7581ad8f88118f97e0b866adda3cdc#readme) to supply your own runtime settings.

## License

The upstream code and changes are distributed under [GPL-3.0](LICENSE). See [NOTICE](NOTICE) and [COPYRIGHT](COPYRIGHT) for upstream attribution.
