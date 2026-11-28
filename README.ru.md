[![English](https://img.shields.io/badge/English-181717?style=for-the-badge)](README.md)

# Патчи сборки OpenFlux

Сборка Linux-сервера и клиента для Mac с Apple silicon из закреплённых исходников OpenFlux v0.17.1 и применённых к этой сборке патчей. Патчи затрагивают восстановление сессий, учёт полос передачи, очистку тестовых ресурсов и привязку к сети на macOS.

## Сборка

Установите Go 1.27.3, Python 3, curl, tar, patch и shasum. Скрипт скачивает закреплённые [исходники OpenFlux](https://github.com/OpenFluxTeam/OpenFlux/tree/f492a1a33b7581ad8f88118f97e0b866adda3cdc), проверяет контрольные суммы файлов и патчей и собирает во временном каталоге. При первой сборке могут скачаться зависимости Go, закреплённые в исходниках.

```sh
sh build.sh check
sh build.sh linux-amd64 ./openflux-linux-amd64
```

На Mac с Apple silicon:

```sh
sh build.sh mac ./openflux-mac
```

После сборки получается исполняемый файл. Для запуска задайте свои параметры по [документации OpenFlux](https://github.com/OpenFluxTeam/OpenFlux/tree/f492a1a33b7581ad8f88118f97e0b866adda3cdc#readme).

## Лицензия

Исходники проекта и изменения распространяются по лицензии [GPL-3.0](LICENSE). Авторство оригинала указано в [NOTICE](NOTICE) и [COPYRIGHT](COPYRIGHT).
