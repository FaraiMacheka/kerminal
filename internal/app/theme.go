package app

type liveTheme struct {
    StatusFG         uint32
    StatusBG         uint32
    StatusMuted      uint32
    SearchFG         uint32
    SearchBG         uint32
    SelectionFG      uint32
    SelectionBG      uint32
    ActiveTabFG      uint32
    ActiveTabBG      uint32
    InactiveTabFG    uint32
    InactiveTabBG    uint32
}

func themeByName(name string) liveTheme {
    switch name {
    case "amber":
        return liveTheme{
            StatusFG:      0x2b1700,
            StatusBG:      0xffc857,
            StatusMuted:   0x6b4d12,
            SearchFG:      0x1f1300,
            SearchBG:      0xffe59d,
            SelectionFG:   0x1f1300,
            SelectionBG:   0xffd166,
            ActiveTabFG:   0x1f1300,
            ActiveTabBG:   0xffd166,
            InactiveTabFG: 0xfff3cf,
            InactiveTabBG: 0x8b5e00,
        }
    case "forest":
        return liveTheme{
            StatusFG:      0xe8f4ec,
            StatusBG:      0x1b4332,
            StatusMuted:   0xb7d1c3,
            SearchFG:      0x081c15,
            SearchBG:      0x95d5b2,
            SelectionFG:   0x081c15,
            SelectionBG:   0x74c69d,
            ActiveTabFG:   0x081c15,
            ActiveTabBG:   0x95d5b2,
            InactiveTabFG: 0xe8f4ec,
            InactiveTabBG: 0x2d6a4f,
        }
    default:
        return liveTheme{
            StatusFG:      0xe0fbfc,
            StatusBG:      0x1d3557,
            StatusMuted:   0xb8d0eb,
            SearchFG:      0x0b132b,
            SearchBG:      0xa8dadc,
            SelectionFG:   0x0b132b,
            SelectionBG:   0x90e0ef,
            ActiveTabFG:   0x0b132b,
            ActiveTabBG:   0xa8dadc,
            InactiveTabFG: 0xe0fbfc,
            InactiveTabBG: 0x457b9d,
        }
    }
}
