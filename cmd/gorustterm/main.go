package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"gorustterm/internal/app"
)

func main() {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportPath, reportErr := app.WriteCrashReport("panic", nil, os.Args, recovered)
			if reportErr != nil {
				log.Fatalf("panic: %v; also failed to write crash report: %v", recovered, reportErr)
			}
			log.Fatalf("panic: %v\ncrash report: %s", recovered, reportPath)
		}
	}()

	var err error
	if len(os.Args) > 1 && os.Args[1] == "--live" {
		flags := flag.NewFlagSet("gorustterm --live", flag.ExitOnError)
		opts := app.LiveOptions{}
		flags.BoolVar(&opts.Local, "local", false, "launch the local shell without showing the launcher")
		flags.StringVar(&opts.Connect, "connect", "", "launch a saved session by name")
		flags.StringVar(&opts.SSHHost, "ssh", "", "quick-connect SSH host")
		flags.StringVar(&opts.SSHUser, "user", "", "quick-connect SSH user")
		flags.IntVar(&opts.SSHPort, "port", 0, "quick-connect SSH port")
		flags.StringVar(&opts.SSHName, "name", "", "saved session name for quick-connect SSH")
		flags.StringVar(&opts.Identity, "identity", "", "identity file for quick-connect SSH")
		flags.StringVar(&opts.ExtraArgs, "extra-args", "", "extra ssh arguments for quick-connect SSH")
		flags.BoolVar(&opts.Save, "save", false, "save the quick-connect SSH session")
		flags.BoolVar(&opts.ImportPutty, "import-putty", false, "import saved PuTTY sessions before launching")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		err = app.RunLive(opts)
	} else if len(os.Args) > 1 && os.Args[1] == "--list-sessions" {
		err = app.ListSessions(os.Stdout)
	} else if len(os.Args) > 1 && os.Args[1] == "--save-session" {
		flags := flag.NewFlagSet("gorustterm --save-session", flag.ExitOnError)
		opts := app.SaveSessionOptions{}
		flags.StringVar(&opts.Name, "name", "", "saved session name")
		flags.BoolVar(&opts.Local, "local", false, "save a local shell session")
		flags.StringVar(&opts.Host, "host", "", "SSH host")
		flags.StringVar(&opts.User, "user", "", "SSH user")
		flags.IntVar(&opts.Port, "port", 0, "SSH port")
		flags.StringVar(&opts.Identity, "identity", "", "SSH identity file")
		flags.StringVar(&opts.ExtraArgs, "extra-args", "", "extra ssh arguments")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		err = app.SaveSession(opts)
	} else if len(os.Args) > 1 && os.Args[1] == "--delete-session" {
		flags := flag.NewFlagSet("gorustterm --delete-session", flag.ExitOnError)
		name := flags.String("name", "", "saved session name to delete")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		err = app.DeleteSession(*name)
	} else if len(os.Args) > 1 && os.Args[1] == "--validate-sessions" {
		err = app.ValidateSessions(os.Stdout)
	} else if len(os.Args) > 1 && os.Args[1] == "--bug-report-bundle" {
		flags := flag.NewFlagSet("gorustterm --bug-report-bundle", flag.ExitOnError)
		path := flags.String("path", "", "write a privacy-safe bug report ZIP to this path")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		err = app.WriteBugReportBundle(*path)
	} else if len(os.Args) > 1 && os.Args[1] == "--export-sessions" {
		flags := flag.NewFlagSet("gorustterm --export-sessions", flag.ExitOnError)
		path := flags.String("path", "", "write saved sessions to this JSON file")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		err = app.ExportSessions(*path)
	} else if len(os.Args) > 1 && os.Args[1] == "--import-sessions" {
		flags := flag.NewFlagSet("gorustterm --import-sessions", flag.ExitOnError)
		path := flags.String("path", "", "read saved sessions from this JSON file")
		if parseErr := flags.Parse(os.Args[2:]); parseErr != nil {
			log.Fatal(parseErr)
		}
		var count int
		count, err = app.ImportSessions(*path)
		if err == nil {
			fmt.Printf("Imported %d session(s).\n", count)
		}
	} else {
		err = app.Run()
	}
	if err != nil {
		reportPath, reportErr := app.WriteCrashReport("error", err, os.Args, nil)
		if reportErr != nil {
			log.Fatalf("%v\nfailed to write crash report: %v", err, reportErr)
		}
		log.Fatal(fmt.Sprintf("%v\ncrash report: %s", err, reportPath))
	}
}
