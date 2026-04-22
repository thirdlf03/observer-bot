package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

var (
	processed       sync.Map // messageID -> struct{}{}
	config          *configStore
	cmdGuildID      string
	registerCmdOnce sync.Once
)

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Printf("warning: .env を読み込めませんでした: %v", err)
	}

	if len(os.Args) >= 2 && os.Args[1] == "debug" {
		os.Exit(runDebug(os.Args[2:]))
	}

	token := strings.TrimSpace(os.Getenv("DISCORD_BOT_TOKEN"))
	if token == "" {
		log.Fatal("DISCORD_BOT_TOKEN が未設定です")
	}

	config = newConfigStore()
	if err := config.Load(); err != nil {
		log.Fatalf("設定読込失敗: %v", err)
	}

	cmdGuildID = strings.TrimSpace(os.Getenv("DISCORD_GUILD_ID"))

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("セッション作成失敗: %v", err)
	}

	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsMessageContent
	session.StateEnabled = true
	session.ShouldReconnectOnError = true

	session.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		onMessageCreate(s, m)
	})
	session.AddHandler(interactionCreate)

	session.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		registerCmdOnce.Do(func() {
			if err := registerSlashCommands(s); err != nil {
				log.Printf("スラッシュコマンド登録に失敗: %v", err)
				return
			}
			mon, sum := config.Get()
			log.Printf("Ready。スラッシュコマンド登録済み。現在の設定 監視=%q 要約依頼先=%q", mon, sum)
		})
	})

	if err := session.Open(); err != nil {
		log.Fatalf("接続失敗: %v", err)
	}
	defer session.Close()

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
	log.Println("終了します")
}

func registerSlashCommands(s *discordgo.Session) error {
	appID := s.State.User.ID
	cmds := []*discordgo.ApplicationCommand{
		{
			Name:        "observer-set-monitored",
			Description: "監視するボットを登録します（サーバー管理権限が必要）",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "bot",
					Description: "監視対象のボット",
					Required:    true,
				},
			},
		},
		{
			Name:        "observer-set-summary",
			Description: "要約を依頼するボットを登録します（サーバー管理権限が必要）",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "bot",
					Description: "要約ボット",
					Required:    true,
				},
			},
		},
		{
			Name:        "observer-status",
			Description: "現在登録されているボット ID を表示します",
		},
	}

	for _, c := range cmds {
		_, err := s.ApplicationCommandCreate(appID, cmdGuildID, c)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
	}
	return nil
}

func interactionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()
	name := data.Name

	if name == "observer-status" {
		mon, sum := config.Get()
		msg := fmt.Sprintf("監視ボット ID: `%s`\n要約依頼ボット ID: `%s`", noneIfEmpty(mon), noneIfEmpty(sum))
		respondEphemeral(s, i, msg)
		return
	}

	if !hasManageGuild(i) {
		respondEphemeral(s, i, "サーバー管理権限（Manage Guild）が必要です。")
		return
	}

	switch name {
	case "observer-set-monitored":
		opt := data.GetOption("bot")
		if opt == nil {
			respondEphemeral(s, i, "オプション bot が見つかりません。")
			return
		}
		u := opt.UserValue(s)
		if u == nil || u.ID == "" {
			respondEphemeral(s, i, "ユーザー情報を取得できませんでした。")
			return
		}
		if !u.Bot {
			respondEphemeral(s, i, "ボットユーザーを選んでください。")
			return
		}
		if err := config.SetMonitoredBotID(u.ID); err != nil {
			respondEphemeral(s, i, fmt.Sprintf("保存に失敗: %v", err))
			return
		}
		respondEphemeral(s, i, fmt.Sprintf("監視ボットを <@%s> に設定しました。", u.ID))

	case "observer-set-summary":
		opt := data.GetOption("bot")
		if opt == nil {
			respondEphemeral(s, i, "オプション bot が見つかりません。")
			return
		}
		u := opt.UserValue(s)
		if u == nil || u.ID == "" {
			respondEphemeral(s, i, "ユーザー情報を取得できませんでした。")
			return
		}
		if !u.Bot {
			respondEphemeral(s, i, "ボットユーザーを選んでください。")
			return
		}
		if err := config.SetSummaryBotID(u.ID); err != nil {
			respondEphemeral(s, i, fmt.Sprintf("保存に失敗: %v", err))
			return
		}
		respondEphemeral(s, i, fmt.Sprintf("要約依頼先を <@%s> に設定しました。", u.ID))
	}
}

func hasManageGuild(i *discordgo.InteractionCreate) bool {
	if i.Member == nil {
		return false
	}
	const mask = discordgo.PermissionManageGuild | discordgo.PermissionAdministrator
	return i.Member.Permissions&mask != 0
}

func respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
	if err != nil {
		log.Printf("InteractionRespond: %v", err)
	}
}

func noneIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "（未設定）"
	}
	return s
}

func onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	monitoredID, summaryID := config.Get()
	if monitoredID == "" || summaryID == "" {
		return
	}

	if m.Author == nil || m.Author.ID != monitoredID || !m.Author.Bot {
		return
	}
	if _, dup := processed.LoadOrStore(m.ID, struct{}{}); dup {
		return
	}

	text := monitoredMessageText(m.Message)
	if strings.TrimSpace(text) == "" {
		return
	}

	go sendForward(s, m.GuildID, m.ChannelID, m.ID, summaryID, text)
}

func monitoredMessageText(msg *discordgo.Message) string {
	if msg == nil {
		return ""
	}
	t := strings.TrimSpace(msg.Content)
	if t != "" {
		return t
	}
	var b strings.Builder
	for _, e := range msg.Embeds {
		if u := strings.TrimSpace(e.URL); u != "" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(u)
		}
	}
	if b.Len() == 0 {
		for _, e := range msg.Embeds {
			if d := strings.TrimSpace(e.Description); d != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(d)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func sendForward(s *discordgo.Session, guildID, channelID, replyToID, summaryBotID, original string) {
	head := fmt.Sprintf("<@%s> ", summaryBotID)
	tail := " 要約して"
	headR := []rune(head)
	tailR := []rune(tail)
	origR := []rune(original)
	avail := 2000 - len(headR) - len(tailR)
	if avail < 0 {
		avail = 0
	}
	if len(origR) > avail {
		origR = origR[:avail]
	}
	body := head + string(origR) + string(tailR)

	_, err := s.ChannelMessageSendReply(channelID, body, &discordgo.MessageReference{
		MessageID: replyToID,
		ChannelID: channelID,
		GuildID:   guildID,
	})
	if err != nil {
		log.Printf("送信失敗: %v", err)
	}
}
