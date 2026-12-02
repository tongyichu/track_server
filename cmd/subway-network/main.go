package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/tongyichu/track_server/internal/subway"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: subway-network region_key overpass.json")
	}
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	network, err := subway.Compile(os.Args[1], data)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(network); err != nil {
		log.Fatal(fmt.Errorf("encode network: %w", err))
	}
}
