package integrations

import "testing"

func TestRenderMinecraftCommandSanitizesEventValues(t *testing.T) {
	command, err := RenderMinecraftCommand("say {username}: {comment}", map[string]string{
		"username": "viewer_name", "comment": "hello everyone", "giftcount": "2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if command != "say viewer_name: hello everyone" {
		t.Fatalf("unexpected command %q", command)
	}
}

func TestRenderMinecraftCommandBlocksUnsafeCommentContext(t *testing.T) {
	if _, err := RenderMinecraftCommand("op {comment}", map[string]string{"comment": "viewer"}); err == nil {
		t.Fatal("comment variable was allowed to alter a privileged command")
	}
	if _, err := RenderMinecraftCommand("say {comment}", map[string]string{"comment": "hello\nstop"}); err == nil {
		t.Fatal("line break in viewer comment was accepted")
	}
}
