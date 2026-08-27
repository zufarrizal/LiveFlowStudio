package integrations

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateMinecraftCommandTemplateAllowsVariablesInAnyCommand(t *testing.T) {
	templates := []string{
		"tellraw @a {comment}",
		"execute as {donator} run say {message}",
		"plugin:command {comment} {donator} {message}",
		"minecraft:{message} @a",
		`minecraft:tellraw @a {"text":"{mediatitle}","clickEvent":{"action":"open_url","value":"{mediaurl}"}}`,
	}
	for _, template := range templates {
		if err := ValidateMinecraftCommandTemplate(template); err != nil {
			t.Fatalf("template %q was rejected: %v", template, err)
		}
	}
}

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

func TestRenderMinecraftCommandAllowsCommentInAnyCommand(t *testing.T) {
	comment := `{"text":"Halo semua!"}`
	command, err := RenderMinecraftCommand("tellraw @a {comment}", map[string]string{"comment": comment})
	if err != nil {
		t.Fatal(err)
	}
	if command != "tellraw @a "+comment {
		t.Fatalf("command = %q, want comment preserved", command)
	}
}

func TestRenderMinecraftCommandBlocksCommentLineBreak(t *testing.T) {
	if _, err := RenderMinecraftCommand("say {comment}", map[string]string{"comment": "hello\nstop"}); err == nil {
		t.Fatal("line break in viewer comment was accepted")
	}
}

func TestRenderMinecraftCommandAllowsSeparatedSaweriaFields(t *testing.T) {
	message := "Halo semua! 🔥 Terima kasih"
	command, err := RenderMinecraftCommand("say {donator} donasi {currency} {amount}: {message}", map[string]string{
		"donator": "Saweria Supporter", "amount": "10000", "currency": "IDR", "message": message,
	})
	if err != nil {
		t.Fatal(err)
	}
	if command != "say Saweria Supporter donasi IDR 10000: "+message {
		t.Fatalf("command = %q, want separated Saweria fields preserved", command)
	}
}

func TestRenderMinecraftCommandAllowsMediaShareFields(t *testing.T) {
	template := `tellraw @a {"text":"[{mediatype}] {mediatitle}","clickEvent":{"action":"open_url","value":"{mediaurl}"}}`
	values := map[string]string{
		"mediatype": "yt", "mediatitle": "Requested Video", "mediaurl": "https://www.youtube.com/watch?v=video123&t=15",
	}
	command, err := RenderMinecraftCommand(template, values)
	if err != nil {
		t.Fatal(err)
	}
	want := `tellraw @a {"text":"[yt] Requested Video","clickEvent":{"action":"open_url","value":"https://www.youtube.com/watch?v=video123&t=15"}}`
	if command != want {
		t.Fatalf("command = %q, want %q", command, want)
	}
}

func TestRenderMinecraftCommandBlocksMediaURLLineBreak(t *testing.T) {
	if _, err := RenderMinecraftCommand("say {mediaurl}", map[string]string{"mediaurl": "https://example.com/watch\nkill @a"}); err == nil {
		t.Fatal("line break in MediaShare URL was accepted")
	}
}

func TestRenderMinecraftCommandRejectsMissingMediaURL(t *testing.T) {
	template := "popchat media * {donator} {currency} {amount} {message} {mediaurl} 90"
	_, err := RenderMinecraftCommand(template, map[string]string{
		"donator": "Someguy", "currency": "IDR", "amount": "69420", "message": "Play this",
	})
	if err == nil || !strings.Contains(err.Error(), "{mediaurl} is empty") {
		t.Fatalf("error = %v, want missing mediaurl error", err)
	}
}

func TestRenderMinecraftCommandRejectsInvalidSaweriaAmount(t *testing.T) {
	if _, err := RenderMinecraftCommand("say {amount}", map[string]string{"amount": "10k"}); err == nil || !strings.Contains(err.Error(), "non-negative integer") {
		t.Fatalf("error = %v, want invalid Saweria amount error", err)
	}
}

func TestRenderMinecraftCommandAllowsDonatorInAnyCommand(t *testing.T) {
	command, err := RenderMinecraftCommand("execute as {donator} run say ready", map[string]string{"donator": "Ayu"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "execute as Ayu run say ready" {
		t.Fatalf("command = %q, want donator preserved", command)
	}
}

func TestRenderMinecraftCommandBlocksSaweriaMessageLineBreak(t *testing.T) {
	if _, err := RenderMinecraftCommand("say {message}", map[string]string{"message": "hello\nstop"}); err == nil {
		t.Fatal("line break in Saweria donation message was accepted")
	}
}

func TestRenderMinecraftCommandLimitsSaweriaMessageLength(t *testing.T) {
	if _, err := RenderMinecraftCommand("say {message}", map[string]string{"message": strings.Repeat("a", 257)}); err == nil {
		t.Fatal("Saweria donation message longer than 256 characters was accepted")
	}
}

func TestRenderMinecraftCommandAllowsSaweriaMessageAsNestedCommand(t *testing.T) {
	command, err := RenderMinecraftCommand("execute as @a run {message}", map[string]string{"message": "kill @a"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "execute as @a run kill @a" {
		t.Fatalf("command = %q, want nested command rendered", command)
	}
}

func TestRenderMinecraftCommandAllowsSaweriaMessageInExecuteCommand(t *testing.T) {
	command, err := RenderMinecraftCommand("execute as @a run say {message}", map[string]string{"message": "Terima kasih!"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "execute as @a run say Terima kasih!" {
		t.Fatalf("command = %q, want execute command rendered", command)
	}
}

func TestRenderMinecraftCommandAllowsSaweriaMessageInCommandStructure(t *testing.T) {
	command, err := RenderMinecraftCommand("execute as {message}", map[string]string{"message": "@a run kill @a"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "execute as @a run kill @a" {
		t.Fatalf("command = %q, want message preserved in command structure", command)
	}
}

func TestRenderMinecraftCommandAllowsSaweriaMessageInsideExecuteArguments(t *testing.T) {
	command, err := RenderMinecraftCommand("execute as {message} run say ready", map[string]string{"message": "@a"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "execute as @a run say ready" {
		t.Fatalf("command = %q, want message preserved as execute argument", command)
	}
}

func TestRenderMinecraftCommandDoesNotMisreadRunScoreHolder(t *testing.T) {
	command := "execute if score run points matches 1 run say ready"
	got, err := RenderMinecraftCommand(command, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if got != command {
		t.Fatalf("command = %q, want %q", got, command)
	}
}

func TestRenderMinecraftCommandAllowsVariableInCommandName(t *testing.T) {
	command, err := RenderMinecraftCommand("minecraft:{message} @a", map[string]string{"message": "kill"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "minecraft:kill @a" {
		t.Fatalf("command = %q, want variable rendered in command name", command)
	}
}

func TestRenderMinecraftCommandAllowsPluginCommand(t *testing.T) {
	command, err := RenderMinecraftCommand("plugin:say {message}", map[string]string{"message": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "plugin:say hello" {
		t.Fatalf("command = %q, want plugin command rendered", command)
	}
}

func TestRenderMinecraftCommandAllowsVanillaNamespacedMessageCommand(t *testing.T) {
	command, err := RenderMinecraftCommand("minecraft:say {message}", map[string]string{"message": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "minecraft:say hello" {
		t.Fatalf("command = %q, want vanilla namespaced message command", command)
	}
}

func TestRenderMinecraftCommandAllowsRunAsMessageText(t *testing.T) {
	command, err := RenderMinecraftCommand("say run {message}", map[string]string{"message": "sekarang"})
	if err != nil {
		t.Fatal(err)
	}
	if command != "say run sekarang" {
		t.Fatalf("command = %q, want run preserved as message text", command)
	}
}

func TestRenderMinecraftCommandDoesNotExpandVariablesInsideSaweriaMessage(t *testing.T) {
	command, err := RenderMinecraftCommand("say {donator}: {message}", map[string]string{
		"donator": "Ayu", "message": "Halo {donator}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if command != "say Ayu: Halo {donator}" {
		t.Fatalf("command = %q, want variable-like donor text preserved literally", command)
	}
}

func TestRenderMinecraftCommandRendersMissingSaweriaMessageAsEmpty(t *testing.T) {
	command, err := RenderMinecraftCommand("say [{message}]", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if command != "say []" {
		t.Fatalf("command = %q, want empty Saweria message", command)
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
	_, err := RenderMinecraftCommands("say ready\nsay {unknown}", map[string]string{"comment": "viewer", "giftcount": "1"})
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
