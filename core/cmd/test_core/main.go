package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
)

func main() {
	dbPath := "/tmp/playnux_test.db"
	_ = os.Remove(dbPath)

	fmt.Println("=== CORE TEST: COMPLETE DATABASE + DIGITAL LIBRARY ===")
	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("Error opening database: %v", err)
	}
	defer db.Close()
	defer os.Remove(dbPath)

	// Simulates the digital account sync (games bought in the cloud and installed on disk)
	now := time.Now()
	sampleGames := []*gamemodel.Game{
		{
			GameID:           "1091500",
			PluginID:         "steam",
			Source:           "Steam",
			Name:             "Cyberpunk 2077",
			IsInstalled:      true,
			InstallDirectory: "/home/gabri/.steam/steam/steamapps/common/Cyberpunk 2077",
			CoverImage:       "https://steamcdn-a.akamaihd.net/steam/apps/1091500/library_600x900.jpg",
			Genres:           []string{"RPG", "Open World", "Sci-Fi"},
			Developers:       []string{"CD PROJEKT RED"},
			Publishers:       []string{"CD PROJEKT RED"},
			Playtime:         154200,
			LastActivity:     &now,
		},
		{
			GameID:      "1207658695",
			PluginID:    "gog",
			Source:      "GOG",
			Name:        "The Witcher 3: Wild Hunt",
			IsInstalled: false, // Bought in the account, but NOT downloaded to the PC
			CoverImage:  "https://images.gog.com/witcher3.jpg",
			Genres:      []string{"RPG", "Fantasy"},
			Developers:  []string{"CD PROJEKT RED"},
			Publishers:  []string{"CD PROJEKT RED"},
			Playtime:    7200,
		},
		{
			GameID:      "epic_death_stranding",
			PluginID:    "epic",
			Source:      "Epic",
			Name:        "Death Stranding",
			IsInstalled: false, // Redeemed in the Epic account, available for download
			CoverImage:  "https://epicgames.com/deathstranding.jpg",
			Genres:      []string{"Action", "Adventure"},
			Developers:  []string{"Kojima Productions"},
			Publishers:  []string{"505 Games"},
		},
	}

	ctx := context.Background()

	// 1. Batch insertion (Upsert)
	start := time.Now()
	if err := db.UpsertGames(ctx, sampleGames); err != nil {
		log.Fatalf("Error during upsert: %v", err)
	}
	fmt.Printf("✓ 3 games from different stores (Steam, GOG, Epic) written with the full table in: %v\n\n", time.Since(start))

	// 2. Instant FTS5 search (fast text search)
	term := "witcher"
	res, err := db.SearchGames(ctx, term, 10)
	if err != nil {
		log.Fatalf("Error during search: %v", err)
	}

	fmt.Printf("🔍 FTS5 search for '%s' returned %d game(s):\n", term, len(res))
	for _, g := range res {
		status := "Available in the Cloud (Not installed)"
		if g.IsInstalled {
			status = "Installed on Disk"
		}
		fmt.Printf("  • [%s] %s | Store: %s | Status: %s\n", g.Source, g.Name, g.Source, status)
	}

	fmt.Println("\n✓ SUCCESS: the database started complete with digital library support for all stores!")
}
