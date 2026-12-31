package main

import (
	"errors"
	"log"
	"log/slog"
	"os"

	"github.com/guildencrantz/tubes/internal/oslog"
	"github.com/spf13/viper"
)

const (
	DEFAULT_LOG_LEVEL = "info"
)

// readConfig reads the config file. A missing config file is fine — defaults
// apply. A malformed one is an error.
func readConfig() error {
	if err := viper.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return err
		}
	}
	return nil
}

func init() {
	viper.SetDefault("log.level", DEFAULT_LOG_LEVEL)

	viper.SetConfigName("tubes") // TODO: Flags.
	//viper.AddConfigPath(os.Getenv("HOME") + "/.config")
	viper.AddConfigPath("$HOME/.config")
	if err := readConfig(); err != nil {
		log.Fatal("Unable to read config: ", err)
	}

	level := viper.GetString("log.level")
	l, err := newLogger(os.Stderr, level, viper.GetString("log.formatter"))
	if err != nil {
		log.Fatal("Unable to configure logger: ", err)
	}
	l, err = withUnifiedLog(l, level)
	if err != nil {
		log.Fatal("Unable to configure unified log: ", err)
	}
	slog.SetDefault(l)
	// SetDefault points the stdlib log package at l; replace that bridge with
	// one that keeps the text out of the message.
	log.SetOutput(stdlogWriter{componentLogger(oslog.CategoryConfig), slog.LevelInfo, "stdlib log"})
	// TODO: Read ~/.ssh/config: https://github.com/kevinburke/ssh_config
}
