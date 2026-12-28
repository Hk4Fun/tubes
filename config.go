package main

import (
	"errors"
	"log"
	"strings"

	"github.com/Sirupsen/logrus"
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

	l, err := logrus.ParseLevel(viper.GetString("log.level"))
	if err != nil {
		log.Fatal("Unable to configure logger: ", err)
	}
	logrus.SetLevel(l)

	if strings.ToLower(viper.GetString("log.formatter")) == "json" {
		logrus.SetFormatter(&logrus.JSONFormatter{})
	}
	// TODO: Read ~/.ssh/config: https://github.com/kevinburke/ssh_config
}
