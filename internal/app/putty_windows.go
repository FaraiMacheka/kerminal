//go:build windows

package app

import (
	"bufio"
	"fmt"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"gorustterm/internal/session"
)

func importPuTTYSessions(store session.Store) (puttyImportResult, error) {
	output, err := exec.Command("reg", "query", `HKCU\Software\SimonTatham\PuTTY\Sessions`, "/s").CombinedOutput()
	if err != nil {
		return puttyImportResult{}, fmt.Errorf("query PuTTY sessions: %w", err)
	}
	parsed, err := parsePuTTYRegistryExport(string(output))
	if err != nil {
		return puttyImportResult{}, err
	}
	result := puttyImportResult{Skipped: parsed.Skipped}
	for _, item := range parsed.Sessions {
		if err := store.Save(item); err != nil {
			return result, fmt.Errorf("save imported PuTTY session %q: %w", item.Name, err)
		}
		result.Imported++
	}
	return result, nil
}

type puttyRegistryParseResult struct {
	Sessions []session.Session
	Skipped  []string
}

func parsePuTTYRegistryExport(raw string) (puttyRegistryParseResult, error) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	blocks := map[string]map[string]string{}
	current := ""
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.HasPrefix(line, "HKEY_CURRENT_USER\\Software\\SimonTatham\\PuTTY\\Sessions\\") {
			current = strings.TrimPrefix(line, "HKEY_CURRENT_USER\\Software\\SimonTatham\\PuTTY\\Sessions\\")
			blocks[current] = map[string]string{}
			continue
		}
		if current == "" || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		name := fields[0]
		value := strings.Join(fields[2:], " ")
		blocks[current][name] = value
	}
	if err := scanner.Err(); err != nil {
		return puttyRegistryParseResult{}, fmt.Errorf("scan PuTTY registry export: %w", err)
	}

	keys := make([]string, 0, len(blocks))
	for name := range blocks {
		keys = append(keys, name)
	}
	sort.Strings(keys)

	result := puttyRegistryParseResult{
		Sessions: make([]session.Session, 0, len(keys)),
	}
	for _, encodedName := range keys {
		values := blocks[encodedName]
		name, err := url.PathUnescape(encodedName)
		if err != nil {
			name = encodedName
		}
		host := strings.TrimSpace(values["HostName"])
		if host == "" {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: missing HostName", name))
			continue
		}
		port := 0
		if rawPort := strings.TrimSpace(values["PortNumber"]); rawPort != "" {
			if parsed, convErr := parseRegistryInt(rawPort); convErr == nil {
				port = parsed
			} else {
				result.Skipped = append(result.Skipped, fmt.Sprintf("%s: invalid PortNumber %q", name, rawPort))
			}
		}
		identity := strings.TrimSpace(values["PublicKeyFile"])
		result.Sessions = append(result.Sessions, session.Session{
			Name:         name,
			Type:         session.TypeSSH,
			Host:         host,
			User:         strings.TrimSpace(values["UserName"]),
			Port:         port,
			IdentityFile: identity,
		})
	}
	return result, nil
}

func parseRegistryInt(value string) (int, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(strings.ToLower(value), "0x") {
		parsed, err := strconv.ParseInt(value[2:], 16, 64)
		return int(parsed), err
	}
	parsed, err := strconv.Atoi(value)
	return parsed, err
}
