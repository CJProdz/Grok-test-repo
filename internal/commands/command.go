package commands

import "github.com/bwmarrin/discordgo"

// Command is a slash command definition plus its interaction handler.
// Add new commands by implementing this type and appending them in All().
type Command struct {
	Spec   *discordgo.ApplicationCommand
	Handle func(s *discordgo.Session, i *discordgo.InteractionCreate)
}

// All returns every slash command the bot should register.
// Keep this as the single list so new commands are easy to add later.
func All() []Command {
	return []Command{
		Ping(),
	}
}

func ByName(name string) (Command, bool) {
	for _, cmd := range All() {
		if cmd.Spec != nil && cmd.Spec.Name == name {
			return cmd, true
		}
	}
	return Command{}, false
}

func Specs() []*discordgo.ApplicationCommand {
	all := All()
	specs := make([]*discordgo.ApplicationCommand, 0, len(all))
	for _, cmd := range all {
		specs = append(specs, cmd.Spec)
	}
	return specs
}
