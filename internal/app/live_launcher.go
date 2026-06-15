package app

import (
    "bufio"
    "fmt"
    "io"
    "path/filepath"
    "strconv"
    "strings"

    "gorustterm/internal/config"
    "gorustterm/internal/session"
    "gorustterm/internal/ssh"
)

type LiveOptions struct {
    Local       bool
    Connect     string
    SSHHost     string
    SSHUser     string
    SSHPort     int
    SSHName     string
    Identity    string
    ExtraArgs   string
    Save        bool
    ImportPutty bool
}

type liveLaunchSpec struct {
    Definition     session.Session
    Command        []string
    DisplayName    string
    AllowReconnect bool
}

func resolveLiveLaunch(cfg config.Config, opts LiveOptions, input io.Reader, output io.Writer) (liveLaunchSpec, error) {
    store, err := openDefaultStore()
    if err != nil {
        return liveLaunchSpec{}, err
    }
    if err := ensureDefaultSessions(store); err != nil {
        return liveLaunchSpec{}, err
    }
    if opts.ImportPutty {
        if count, err := importPuTTYSessions(store); err != nil {
            return liveLaunchSpec{}, err
        } else if count > 0 {
            fmt.Fprintf(output, "Imported %d PuTTY session(s).\n", count)
        }
    }

    switch {
    case opts.Local:
        return localLaunchSpec(), nil
    case strings.TrimSpace(opts.Connect) != "":
        saved, ok := findSessionByName(store.List(), opts.Connect)
        if !ok {
            return liveLaunchSpec{}, fmt.Errorf("saved session %q not found", opts.Connect)
        }
        return launchSpecFromSession(cfg, saved)
    case strings.TrimSpace(opts.SSHHost) != "":
        definition := quickConnectSession(opts)
        if opts.Save {
            if err := store.Save(definition); err != nil {
                return liveLaunchSpec{}, fmt.Errorf("save ssh session: %w", err)
            }
        }
        return launchSpecFromSession(cfg, definition)
    default:
        return promptForLaunch(cfg, store.List(), input, output, store)
    }
}

func openDefaultStore() (*session.FileStore, error) {
    return session.NewFileStore(filepath.Join(outputDir(), "sessions.json"))
}

func ensureDefaultSessions(store session.Store) error {
    return store.Save(session.Session{Name: "Local Shell", Type: session.TypeLocal})
}

func localLaunchSpec() liveLaunchSpec {
    return liveLaunchSpec{
        Definition: session.Session{Name: "Local Shell", Type: session.TypeLocal},
        DisplayName: "Local Shell",
    }
}

func launchSpecFromSession(cfg config.Config, definition session.Session) (liveLaunchSpec, error) {
    spec := liveLaunchSpec{Definition: definition, DisplayName: definition.Name}
    if definition.Type != session.TypeSSH {
        return spec, nil
    }

    command, err := ssh.Builder{DefaultPort: cfg.SSH.DefaultPort}.Build(definition)
    if err != nil {
        return liveLaunchSpec{}, fmt.Errorf("build ssh command: %w", err)
    }
    spec.Command = command
    spec.AllowReconnect = true
    if target := sshTarget(definition); target != "" {
        spec.DisplayName = target
    }
    return spec, nil
}

func promptForLaunch(cfg config.Config, saved []session.Session, input io.Reader, output io.Writer, store session.Store) (liveLaunchSpec, error) {
    reader := bufio.NewReader(input)

    fmt.Fprintln(output, "GoRustTerm launcher")
    fmt.Fprintln(output, "1) Local Shell")
    fmt.Fprintln(output, "2) Quick Connect SSH")

    indexed := make([]session.Session, 0, len(saved))
    for _, item := range saved {
        if item.Type == session.TypeLocal {
            continue
        }
        indexed = append(indexed, item)
        fmt.Fprintf(output, "%d) Saved: %s\n", len(indexed)+2, sessionLabel(item))
    }
    fmt.Fprint(output, "Selection [1]: ")

    choice, err := readTrimmedLine(reader)
    if err != nil {
        return liveLaunchSpec{}, err
    }
    if choice == "" || choice == "1" {
        return localLaunchSpec(), nil
    }
    if choice == "2" {
        definition, save, err := promptForQuickConnect(reader, output)
        if err != nil {
            return liveLaunchSpec{}, err
        }
        if save {
            if err := store.Save(definition); err != nil {
                return liveLaunchSpec{}, fmt.Errorf("save ssh session: %w", err)
            }
        }
        return launchSpecFromSession(cfg, definition)
    }

    selected, err := strconv.Atoi(choice)
    if err != nil {
        return liveLaunchSpec{}, fmt.Errorf("invalid selection %q", choice)
    }
    index := selected - 3
    if index < 0 || index >= len(indexed) {
        return liveLaunchSpec{}, fmt.Errorf("selection %q is out of range", choice)
    }
    return launchSpecFromSession(cfg, indexed[index])
}

func promptForQuickConnect(reader *bufio.Reader, output io.Writer) (session.Session, bool, error) {
    host, err := prompt(reader, output, "Host", "")
    if err != nil {
        return session.Session{}, false, err
    }
    user, err := prompt(reader, output, "User", "")
    if err != nil {
        return session.Session{}, false, err
    }
    portText, err := prompt(reader, output, "Port", "")
    if err != nil {
        return session.Session{}, false, err
    }
    identity, err := prompt(reader, output, "Identity file", "")
    if err != nil {
        return session.Session{}, false, err
    }
    extraArgs, err := prompt(reader, output, "Extra ssh args", "")
    if err != nil {
        return session.Session{}, false, err
    }
    name, err := prompt(reader, output, "Saved session name", defaultQuickConnectName(host, user))
    if err != nil {
        return session.Session{}, false, err
    }
    saveText, err := prompt(reader, output, "Save this session? [y/N]", "n")
    if err != nil {
        return session.Session{}, false, err
    }

    port := 0
    if portText != "" {
        port, err = strconv.Atoi(portText)
        if err != nil {
            return session.Session{}, false, fmt.Errorf("invalid port %q", portText)
        }
    }

    definition := session.Session{
        Name:         name,
        Type:         session.TypeSSH,
        Host:         host,
        User:         user,
        Port:         port,
        IdentityFile: identity,
        ExtraArgs:    strings.Fields(extraArgs),
    }
    return definition, strings.EqualFold(saveText, "y") || strings.EqualFold(saveText, "yes"), nil
}

func quickConnectSession(opts LiveOptions) session.Session {
    name := strings.TrimSpace(opts.SSHName)
    if name == "" {
        name = defaultQuickConnectName(opts.SSHHost, opts.SSHUser)
    }
    return session.Session{
        Name:         name,
        Type:         session.TypeSSH,
        Host:         strings.TrimSpace(opts.SSHHost),
        User:         strings.TrimSpace(opts.SSHUser),
        Port:         opts.SSHPort,
        IdentityFile: strings.TrimSpace(opts.Identity),
        ExtraArgs:    strings.Fields(opts.ExtraArgs),
    }
}

func defaultQuickConnectName(host, user string) string {
    target := strings.TrimSpace(host)
    if user = strings.TrimSpace(user); user != "" {
        target = user + "@" + target
    }
    if target == "" {
        return "Quick Connect SSH"
    }
    return "SSH " + target
}

func findSessionByName(items []session.Session, name string) (session.Session, bool) {
    needle := strings.TrimSpace(name)
    for _, item := range items {
        if strings.EqualFold(item.Name, needle) {
            return item, true
        }
    }
    return session.Session{}, false
}

func sshTarget(definition session.Session) string {
    if definition.Type != session.TypeSSH {
        return definition.Name
    }
    target := definition.Host
    if strings.TrimSpace(definition.User) != "" {
        target = definition.User + "@" + definition.Host
    }
    return target
}

func sessionLabel(definition session.Session) string {
    if definition.Type == session.TypeLocal {
        return definition.Name
    }
    target := sshTarget(definition)
    if definition.Port > 0 {
        target += fmt.Sprintf(":%d", definition.Port)
    }
    return fmt.Sprintf("%s (%s)", definition.Name, target)
}

func prompt(reader *bufio.Reader, output io.Writer, label, defaultValue string) (string, error) {
    if defaultValue != "" {
        fmt.Fprintf(output, "%s [%s]: ", label, defaultValue)
    } else {
        fmt.Fprintf(output, "%s: ", label)
    }

    value, err := readTrimmedLine(reader)
    if err != nil {
        return "", err
    }
    if value == "" {
        return defaultValue, nil
    }
    return value, nil
}

func readTrimmedLine(reader *bufio.Reader) (string, error) {
    line, err := reader.ReadString('\n')
    if err != nil && line == "" {
        return "", err
    }
    return strings.TrimSpace(line), nil
}
