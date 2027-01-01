package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func secret() string { var key [32]byte; rand.Read(key[:]); return hex.EncodeToString(key[:]) }
func initConfig() error {
	raw, err := os.ReadFile("config.example.json")
	if err != nil {
		return err
	}
	var c Config
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	c.Token, c.VerifyToken, c.AppSecret = secret(), secret(), secret()
	if err = os.MkdirAll("local", 0700); err != nil {
		return err
	}
	f, err := os.OpenFile("local/config.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(c); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func (g *Gateway) check(ctx context.Context) error {
	for _, x := range g.Customers {
		if !g.allowed(ctx, x) {
			return fmt.Errorf("business room check failed: verify user IDs, membership, invite-only policy and encryption status")
		}
	}
	if !g.challenge(ctx) {
		return fmt.Errorf("callback challenge failed")
	}
	fmt.Printf("Passed identity, %d business room(s) and webhook challenge. No messages sent.\n", len(g.Customers))
	return nil
}
func (c Config) complete() bool {
	if !c.valid() || strings.TrimSpace(c.Name) == "" || !digits(strings.TrimPrefix(c.Phone, "+")) || c.MatrixToken == c.Token || c.MatrixToken == c.VerifyToken || c.MatrixToken == c.AppSecret {
		return false
	}
	for _, x := range c.Customers {
		if strings.HasPrefix(x.Room, "!replace:") {
			return false
		}
	}
	return true
}
