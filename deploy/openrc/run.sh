#!/bin/sh
# observer-bot 起動ラッパー（環境変数は /etc/observer-bot.env から読み込み）
set -eu
ENV_FILE="${ENV_FILE:-/etc/observer-bot.env}"
if [ ! -f "$ENV_FILE" ]; then
	echo "observer-bot: 設定ファイルがありません: $ENV_FILE" >&2
	exit 1
fi
set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a
cd "${APP_DIR:-/opt/observer-bot}"
exec /usr/local/bin/observer-bot
