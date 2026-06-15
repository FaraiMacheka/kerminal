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
