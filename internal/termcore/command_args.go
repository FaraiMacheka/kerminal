package termcore

func encodeCommandArgs(args []string) []byte {
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" {
			continue
		}
		filtered = append(filtered, arg)
	}
	if len(filtered) == 0 {
		return nil
	}

	payloadLen := 0
	for _, arg := range filtered {
		payloadLen += len(arg) + 1
	}

	payload := make([]byte, 0, payloadLen)
	for _, arg := range filtered {
		payload = append(payload, arg...)
		payload = append(payload, 0)
	}
	return payload
}
