package main

import (
	"github.com/Sirupsen/logrus"
	"github.com/getlantern/systray"
	"github.com/spf13/viper"
)

// sshConfigs parses the "ssh" config section into a list of SSH targets.
func sshConfigs() ([]*SSH, error) {
	sc := []*SSH{}
	if err := viper.UnmarshalKey("ssh", &sc); err != nil {
		return nil, err
	}
	return sc, nil
}

func main() {
	sc, err := sshConfigs()
	if err != nil {
		logrus.WithField("function", "main").Fatal("Unable to parse ssh config: ", err)
	}

	systray.Run(
		func() { // OnReady
			systray.SetTitle("tubes")

			r := systray.AddMenuItem("Restart", "")
			go func() {
				for range r.ClickedCh {
					sc = restart(sc)
				}
			}()
			q := systray.AddMenuItem("Quit", "")
			go func() {
				<-q.ClickedCh
				systray.Quit()
			}()

			systray.AddSeparator()

			for _, s := range sc {
				s.Finalize()
				s.systray() // Add the menu item before tunneling so connection indicators show correctly.
				if err := s.Tunnel(); err != nil {
					logrus.WithField("ssh", s.Name).WithError(err).Error("tunnel setup failed")
				}
			}
		},
		func() { // OnExit
			for _, s := range sc {
				s.Close()
			}
		},
	)
}

func restart(sc []*SSH) []*SSH {
	log := logrus.WithField("function", "restart")
	log.Warn("Restarting")
	defer log.Info("Restart complete")

	for _, s := range sc {
		s.Close()
	}

	var err error
	sc, err = sshConfigs()
	if err != nil {
		// Don't kill the app from a menu click; report and leave tunnels down.
		log.Error("Unable to parse ssh config: ", err)
		return sc
	}
	for _, s := range sc {
		s.Finalize()
		s.systray()
		if err := s.Tunnel(); err != nil {
			log.WithField("ssh", s.Name).WithError(err).Error("tunnel setup failed")
		}
	}

	return sc
}
