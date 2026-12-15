package schema

import "os"

func AuthRuntimeVersion() int {
	switch os.Getenv("AUTH_SIGNUP_EVENTS") {
	case "true":
		if os.Getenv("AUTH_PREMIUM_NOTICES") == "true" && os.Getenv("AUTH_FOLLOW_ENABLED") == "true" {
			return 8
		}
		return -1
	case "", "false":
	default:
		return -1
	}
	switch os.Getenv("AUTH_PREMIUM_NOTICES") {
	case "true":
		if os.Getenv("AUTH_FOLLOW_ENABLED") == "true" {
			return 7
		}
		return -1
	case "", "false":
	default:
		return -1
	}
	switch os.Getenv("AUTH_FOLLOW_ENABLED") {
	case "", "false":
		return AuthVersion
	case "true":
		return 5
	default:
		return -1
	}
}
