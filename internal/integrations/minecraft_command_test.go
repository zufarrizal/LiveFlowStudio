package integrations

import (
	"reflect"
	"strings"
	"testing"
)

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

func TestRenderMinecraftCommandsRendersEachNonEmptyLine(t *testing.T) {
	commands, err := RenderMinecraftCommands("/say Gift from {username}\r\n\r\ntime set day\nweather clear", map[string]string{
		"username": "viewer_name", "giftcount": "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"say Gift from viewer_name", "time set day", "weather clear"}
	if !reflect.DeepEqual(commands, want) {
		t.Fatalf("commands = %#v, want %#v", commands, want)
	}
}

func TestRenderMinecraftCommandsReportsInvalidLine(t *testing.T) {
	_, err := RenderMinecraftCommands("say ready\nop {comment}", map[string]string{"comment": "viewer", "giftcount": "1"})
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error = %v, want line 2 validation error", err)
	}
}

func TestRenderMinecraftCommandsStillBlocksInjectedViewerLineBreak(t *testing.T) {
	_, err := RenderMinecraftCommands("say {comment}\ntime set day", map[string]string{"comment": "hello\nstop", "giftcount": "1"})
	if err == nil {
		t.Fatal("line break in viewer comment was accepted")
	}
}
