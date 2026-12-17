package container

import "testing"

func TestFoundationDefaultDisabled(t *testing.T) {
	c := DefaultConfig()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, enable := range []func(*Config){func(c *Config) { c.Inbox = true }, func(c *Config) { c.Moderation = true }, func(c *Config) { c.Digest = true }, func(c *Config) { c.Realtime = true }, func(c *Config) { c.Email = true }, func(c *Config) { c.Reminders = true }} {
		c = DefaultConfig()
		enable(&c)
		if c.Validate() == nil {
			t.Fatal("enabled unreviewed feature")
		}
	}
}
