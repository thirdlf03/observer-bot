#!/bin/sh
# Alpine Linux 上で root として実行。ビルド・配置・OpenRC 登録まで行います。
set -eu

die() {
	echo "$*" >&2
	exit 1
}

[ "$(id -u)" = "0" ] || die "root で実行してください（sudo sh deploy/openrc/install.sh）"

HERE=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
REPO=$(CDPATH= cd -- "$HERE/../.." && pwd)

BINARY=/usr/local/bin/observer-bot
RUNDIR=/usr/local/libexec/observer-bot
RUNSH=$RUNDIR/run.sh

command -v go >/dev/null 2>&1 || die "go が見つかりません: apk add go"
command -v rc-update >/dev/null 2>&1 || die "OpenRC がありません: apk add openrc"

install -d -m0755 "$RUNDIR"
install -m0755 "$HERE/run.sh" "$RUNSH"

if ! id observer >/dev/null 2>&1; then
	adduser -D -H observer || die "adduser に失敗"
fi

install -d -m0750 -o observer /opt/observer-bot

(
	cd "$REPO" || exit 1
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$BINARY" .
) || die "go build に失敗"

install -m0755 "$HERE/observer-bot" /etc/init.d/observer-bot

if [ ! -f /etc/observer-bot.env ]; then
	install -m0600 "$REPO/.env.example" /etc/observer-bot.env
fi

rc-update add observer-bot default 2>/dev/null || true

echo ""
echo "インストールは完了しました（ビルド・配置・runlevel default への登録）。"
echo ""
echo "そのままでは動きません。Discord ボットトークンは空のため、次が必須です。"
echo ""
echo "  1. vi /etc/observer-bot.env"
echo "     DISCORD_BOT_TOKEN=（Developer Portal のトークン）"
echo "  2. rc-service observer-bot start"
echo "  3. rc-service observer-bot status"
echo ""
echo "（初回はスラッシュコマンドで監視ボット／要約ボット ID も登録してください。）"
