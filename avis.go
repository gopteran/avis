package main

import (
	"fmt"
	"log"
)

func main() {
	// Example usage
	bot, err := createBot()
	if err != nil {
		log.Fatal("\nFailed to create bot: ", err)
	}
	defer bot.Close()

	fmt.Println("Bot session created successfully!")
}
