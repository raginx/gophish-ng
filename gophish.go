package main

/*
gophish - Open-Source Phishing Framework

The MIT License (MIT)

Copyright (c) 2013 Jordan Wright

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
*/
import (
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"

	"gopkg.in/alecthomas/kingpin.v2"

	"github.com/raginx/gophish-ng/audit"
	"github.com/raginx/gophish-ng/config"
	"github.com/raginx/gophish-ng/controllers"
	"github.com/raginx/gophish-ng/dialer"
	"github.com/raginx/gophish-ng/imap"
	"github.com/raginx/gophish-ng/ldap"
	"github.com/raginx/gophish-ng/ldapsync"
	log "github.com/raginx/gophish-ng/logger"
	"github.com/raginx/gophish-ng/middleware"
	"github.com/raginx/gophish-ng/models"
	"github.com/raginx/gophish-ng/oidcauth"
	"github.com/raginx/gophish-ng/webhook"
)

const (
	modeAll   string = "all"
	modeAdmin string = "admin"
	modePhish string = "phish"
)

var (
	configPath    = kingpin.Flag("config", "Location of config.json.").Default("./config.json").String()
	disableMailer = kingpin.Flag("disable-mailer", "Disable the mailer (for use with multi-system deployments)").Bool()
	mode          = kingpin.Flag("mode", fmt.Sprintf("Run the binary in one of the modes (%s, %s or %s)", modeAll, modeAdmin, modePhish)).
			Default("all").Enum(modeAll, modeAdmin, modePhish)
)

func main() {
	// Load the version

	version, err := os.ReadFile("./VERSION")
	if err != nil {
		log.Fatal(err)
	}
	kingpin.Version(string(version))

	// Parse the CLI flags and load the config
	kingpin.CommandLine.HelpFlag.Short('h')
	kingpin.Parse()

	// Load the config
	conf, err := config.LoadConfig(*configPath)
	// Just warn if a contact address hasn't been configured
	if err != nil {
		log.Fatal(err)
	}
	if conf.ContactAddress == "" {
		log.Warnf("No contact address has been configured.")
		log.Warnf("Please consider adding a contact_address entry in your config.json")
	}
	config.Version = strings.TrimSpace(string(version))

	// Configure our various upstream clients to make sure that we restrict
	// outbound connections as needed.
	if err := dialer.SetAllowedHosts(conf.AdminConf.AllowedInternalHosts); err != nil {
		log.Fatal(err)
	}
	webhook.SetTransport(&http.Transport{
		DialContext: dialer.Dialer().DialContext,
	})

	err = log.Setup(conf.Logging)
	if err != nil {
		log.Fatal(err)
	}

	// Setup the audit log sink (no-op unless enabled in config).
	if err := audit.Setup(conf.AuditLog); err != nil {
		log.Fatal(err)
	}
	defer func() { _ = audit.Close() }()

	// Provide the option to disable the built-in mailer
	// Setup the global variables and settings
	err = models.Setup(conf)
	if err != nil {
		log.Fatal(err)
	}

	// Unlock any maillogs that may have been locked for processing
	// when Gophish was last shutdown.
	err = models.UnlockAllMailLogs()
	if err != nil {
		log.Fatal(err)
	}

	// Setup LDAP authentication (no-op unless enabled in config).
	ldapAuth, err := ldap.NewAuthenticator(conf.LDAP)
	if err != nil {
		log.Fatal(err)
	}

	// Setup OIDC authentication (no-op unless enabled in config). Provider
	// discovery is deferred to first use, so an unreachable provider does not
	// block startup or the local break-glass login.
	oidcAuth, err := oidcauth.NewAuthenticator(conf.OIDC)
	if err != nil {
		log.Fatal(err)
	}

	// Create our servers
	adminOptions := []controllers.AdminServerOption{
		controllers.WithLDAP(ldapAuth),
		controllers.WithOIDC(oidcAuth),
	}
	if *disableMailer {
		adminOptions = append(adminOptions, controllers.WithWorker(nil))
	}
	adminConfig := conf.AdminConf
	adminServer := controllers.NewAdminServer(adminConfig, adminOptions...)
	middleware.Store.Options.Secure = adminConfig.UseTLS

	phishConfig := conf.PhishConf
	phishServer := controllers.NewPhishingServer(phishConfig)

	imapMonitor := imap.NewMonitor()
	ldapMonitor := ldapsync.NewMonitor()
	if *mode == "admin" || *mode == "all" {
		go adminServer.Start()
		go func() {
			if err := imapMonitor.Start(); err != nil {
				log.Error(err)
			}
		}()
		go func() {
			if err := ldapMonitor.Start(); err != nil {
				log.Error(err)
			}
		}()
	}
	if *mode == "phish" || *mode == "all" {
		go phishServer.Start()
	}

	// Handle graceful shutdown
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
	log.Info("CTRL+C Received... Gracefully shutting down servers")
	if *mode == modeAdmin || *mode == modeAll {
		if err := adminServer.Shutdown(); err != nil {
			log.Error(err)
		}
		if err := imapMonitor.Shutdown(); err != nil {
			log.Error(err)
		}
		if err := ldapMonitor.Shutdown(); err != nil {
			log.Error(err)
		}
	}
	if *mode == modePhish || *mode == modeAll {
		if err := phishServer.Shutdown(); err != nil {
			log.Error(err)
		}
	}

}
