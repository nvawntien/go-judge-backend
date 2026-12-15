package schema

import "os"

func AuthRuntimeVersion() int {
	switch os.Getenv("AUTH_FOLLOW_ENABLED") {
	case "", "false":
		return AuthVersion
	case "true":
		return 5
	default:
		return -1
	}
}
