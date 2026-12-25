package app

import (
	"strconv"
	"strings"
)

func validateSetupPort(protocol string, port int) error {
	if port < 1 || port > 65535 {
		return cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be from 1 to 65535"}
	}
	return nil
}

func parseSetupPort(protocol, answer string) (int, error) {
	value, err := strconv.Atoi(answer)
	if err != nil {
		return 0, cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be a decimal integer from 1 to 65535"}
	}
	return value, validateSetupPort(protocol, value)
}

func parseSetupSMTPPort(answer string, implicit bool) (int, bool, error) {
	if fields := strings.Fields(answer); len(fields) == 2 {
		switch mode := strings.ToLower(fields[1]); mode {
		case "implicit", "starttls":
			implicit = mode == "implicit"
			answer = fields[0]
		default:
			return 0, false, cliError{exit: 2, code: "validation_error", msg: "SMTP mode must be starttls or implicit"}
		}
	}
	port, err := parseSetupPort("SMTP", answer)
	return port, implicit, err
}
