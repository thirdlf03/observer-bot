package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// runDebug は指定チャンネルの直近メッセージから、監視対象ボットが書いた最新 1 件を選び、
// 通常運用と同じ sendForward を同期的に実行する。
func runDebug(args []string) int {
	fs := flag.NewFlagSet("debug", flag.ExitOnError)
	fs.SetOutput(os.Stderr)
	channelID := fs.String("channel", os.Getenv("DISCORD_DEBUG_CHANNEL_ID"), "メッセージを取得するチャンネル ID")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "使い方: %s debug -channel <チャンネルID>\n", os.Args[0])
		fmt.Fprintf(fs.Output(), "  または環境変数 DISCORD_DEBUG_CHANNEL_ID を設定\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if strings.TrimSpace(*channelID) == "" {
		fs.Usage()
		return 2
	}

	token := strings.TrimSpace(os.Getenv("DISCORD_BOT_TOKEN"))
	if token == "" {
		log.Println("DISCORD_BOT_TOKEN が未設定です")
		return 1
	}

	config = newConfigStore()
	if err := config.Load(); err != nil {
		log.Printf("設定読込失敗: %v", err)
		return 1
	}

	monitoredID, summaryID := config.Get()
	if monitoredID == "" || summaryID == "" {
		log.Println("監視ボット／要約依頼ボットが未設定です（スラッシュコマンドまたは設定ファイル）")
		return 1
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Printf("セッション作成失敗: %v", err)
		return 1
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsMessageContent

	if err := session.Open(); err != nil {
		log.Printf("接続失敗: %v", err)
		return 1
	}
	defer session.Close()

	ch, err := session.Channel(*channelID)
	if err != nil {
		log.Printf("チャンネル取得失敗: %v", err)
		return 1
	}
	guildID := ch.GuildID

	msgs, err := session.ChannelMessages(*channelID, 100, "", "", "")
	if err != nil {
		log.Printf("メッセージ取得失敗: %v", err)
		return 1
	}

	for _, msg := range msgs {
		if msg.Author == nil || msg.Author.ID != monitoredID || !msg.Author.Bot {
			continue
		}

		body := monitoredMessageText(msg)
		log.Printf("debug: 監視ボット最新メッセージ id=%s channel=%s", msg.ID, msg.ChannelID)

		if strings.TrimSpace(body) == "" {
			log.Println("debug: 本文・Embed から参照できるテキストが無いため、転送はしません（本番でも同様に無視されます）")
			return 1
		}

		sendForward(session, guildID, msg.ChannelID, msg.ID, summaryID, body)
		log.Println("debug: sendForward 完了")
		return 0
	}

	log.Println("直近 100 件に監視対象ボットのメッセージがありませんでした")
	return 1
}
