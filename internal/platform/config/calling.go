package config

// Private calls can only be enabled for the acknowledged isolated test database.
// No production/staging override exists in this phase.
func LoadCalling(lookup LookupEnv, env Environment, db DatabaseConfig, liveEnabled bool) (bool, error) {
	if lookup == nil {
		return false, invalid("PRIVATE_CALLS_ENABLED", "lookup required")
	}
	raw, _ := lookup("PRIVATE_CALLS_ENABLED")
	if raw == "" || raw == "false" {
		return false, nil
	}
	if raw != "true" {
		return false, invalid("PRIVATE_CALLS_ENABLED", "must be true or false")
	}
	ack, _ := lookup("PRIVATE_CALLS_TEST_ACK")
	if env != Test || db.Name != "biho_live_test" || db.User != "biho_live_test_app" || ack != "biho_live_test" || !liveEnabled {
		return false, invalid("PRIVATE_CALLS_ENABLED", "requires acknowledged isolated test database and LiveKit; production/staging unavailable")
	}
	return true, nil
}
