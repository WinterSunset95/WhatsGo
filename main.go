package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/WinterSunset95/WhatsGo/client"
	"github.com/WinterSunset95/WhatsGo/repo"
	"github.com/WinterSunset95/WhatsGo/tui"
	"github.com/mdp/qrterminal"
)

func setupDirectories() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	whatsGoDir := filepath.Join(homeDir, ".whatsgo")
	dirs := []string{
		whatsGoDir,
		filepath.Join(whatsGoDir, "media"),
		filepath.Join(whatsGoDir, "stickers"),
		filepath.Join(whatsGoDir, "logs"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("failed to create %s: %w", dir, err)
		}
	}

	return whatsGoDir, nil
}

func main() {
	baseDir, err := setupDirectories()
	if err != nil {
		panic(fmt.Sprintf("Failed to setup directories: %v", err))
	}

	dbPath := filepath.Join(baseDir, "whatsgo.db")
	deviceDBPath := filepath.Join(baseDir, "device.db")

	repository, err := repo.NewSQLiteRepo(dbPath)
	if err != nil {
		panic(fmt.Sprintf("Failed to initialize database: %v", err))
	}

	waClient, err := client.NewWhatsAppClient(deviceDBPath, repository)
	if err != nil {
		panic(fmt.Sprintf("Failed to initialize WhatsApp client: %v", err))
	}

	appUI := tui.NewAppUI(waClient, repository)

	waClient.OnQR = func(qrCode string) {
		// Generate the ANSI QR code into an in-memory buffer instead of stdout
		buf := new(bytes.Buffer)
		qrterminal.GenerateHalfBlock(qrCode, qrterminal.L, buf)
		
		// Send the ANSI string to the TUI
		appUI.ShowQR(buf.String())
	}

	go func() {
		if err := waClient.Connect(); err != nil {
			// Log connection errors
		}
		// waClient.Connect() blocks until the QR pairing loop is finished.
		// Once it returns, we are successfully logged in!
		appUI.HideQR()
		waClient.SyncContacts()
	}()

	if err := appUI.Run(); err != nil {
		panic(fmt.Sprintf("UI crashed: %v", err))
	}

	waClient.Disconnect()
}
