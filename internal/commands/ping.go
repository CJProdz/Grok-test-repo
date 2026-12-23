package commands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

func Ping() Command {
	return Command{
		Spec: &discordgo.ApplicationCommand{
			Name:        "ping",
			Description: "Replies with pong and the bot's latency",
		},
		Handle: handlePing,
	}
}

func handlePing(s *discordgo.Session, i *discordgo.InteractionCreate) {
	latencyMS := s.HeartbeatLatency().Milliseconds()
	content := fmt.Sprintf("Pong! Latency: %dms", latencyMS)
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
		},
	})
}
