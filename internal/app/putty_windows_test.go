//go:build windows

package app

import "testing"

func TestParsePuTTYRegistryExport(t *testing.T) {
    raw := "HKEY_CURRENT_USER\\Software\\SimonTatham\\PuTTY\\Sessions\\Prod%20SSH\r\n    HostName    REG_SZ    example.com\r\n    UserName    REG_SZ    alice\r\n    PortNumber    REG_DWORD    0x16\r\n    PublicKeyFile    REG_SZ    C:\\keys\\id_ed25519.ppk\r\n"

    sessions, err := parsePuTTYRegistryExport(raw)
    if err != nil {
        t.Fatalf("parsePuTTYRegistryExport() error = %v", err)
    }
    if len(sessions) != 1 {
        t.Fatalf("len(sessions) = %d, want 1", len(sessions))
    }
    if sessions[0].Name != "Prod SSH" {
        t.Fatalf("Name = %q, want %q", sessions[0].Name, "Prod SSH")
    }
    if sessions[0].Port != 22 {
        t.Fatalf("Port = %d, want 22", sessions[0].Port)
    }
}
