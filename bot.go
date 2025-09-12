package main

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
	"github.com/spf13/viper"
)

// createBot creates a Discord bot session using either the bot token
// or falls back to a bearer token if available.
func createBot() (*discordgo.Session, error) {
	token := getBotToken()
	if token != "" {
		return discordgo.New("Bot " + token)
	}

	token = getBearerToken()
	if token != "" {
		fmt.Println("Using bearer token instead of bot token...")
		return discordgo.New("Bearer " + token)
	}

	return nil, fmt.Errorf("no bot or bearer token set")
}

// getBotToken retrieves the bot token from viper config.
func getBotToken() string {
	if !viper.IsSet("bot_token") {
		return ""
	}
	return viper.GetString("bot_token")
}

// getBearerToken retrieves the bearer token from viper config.
func getBearerToken() string {
	if !viper.IsSet("bearer_token") {
		return ""
	}
	return viper.GetString("bearer_token")
}
