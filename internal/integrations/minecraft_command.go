package integrations

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var minecraftMessageCommands = map[string]struct{}{
	"say": {}, "me": {}, "msg": {}, "tell": {}, "w": {},
}

var minecraftTemplateVariable = regexp.MustCompile(`\{([a-zA-Z][a-zA-Z0-9_]*)\}`)

func ValidateMinecraftCommandTemplate(command string) error {
	_, err := RenderMinecraftCommands(command, map[string]string{
		"username": "viewer_name", "nickname": "Viewer Name", "comment": "Hello stream",
		"donator": "Saweria Supporter", "amount": "10000", "currency": "IDR", "message": "Thank you!",
		"giftname": "Rose", "giftcount": "1",
	})
	return err
}

// RenderMinecraftCommands treats each non-empty line as an independent command.
// Event values are still rendered and validated separately for every command so
// a line break received from TikTok cannot inject an additional command.
func RenderMinecraftCommands(template string, values map[string]string) ([]string, error) {
	template = strings.ReplaceAll(template, "\r\n", "\n")
	template = strings.ReplaceAll(template, "\r", "\n")
	lines := strings.Split(template, "\n")
	commands := make([]string, 0, len(lines))
	for index, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		command, err := RenderMinecraftCommand(line, values)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", index+1, err)
		}
		commands = append(commands, command)
	}
	if len(commands) == 0 {
		return nil, errors.New("Minecraft command is empty")
	}
	return commands, nil
}

func RenderMinecraftCommand(command string, values map[string]string) (string, error) {
	command = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(command), "/"))
	if command == "" {
		return "", errors.New("Minecraft command is empty")
	}
	if err := rejectMinecraftControlCharacters(command); err != nil {
		return "", fmt.Errorf("Minecraft command template: %w", err)
	}
	fields := strings.Fields(command)
	if len(fields) == 0 || minecraftTemplateVariable.MatchString(fields[0]) {
		return "", errors.New("Minecraft command name cannot be supplied by an event variable")
	}
	root := minecraftCommandBase(fields[0])
	_, messageCommand := minecraftMessageCommands[root]

	replacements := map[string]string{
		"username": "", "nickname": "", "comment": "",
		"donator": "", "amount": "", "currency": "", "message": "",
		"giftname": "", "giftcount": "0",
	}
	for _, match := range minecraftTemplateVariable.FindAllStringSubmatch(command, -1) {
		if _, supported := replacements[match[1]]; !supported {
			return "", fmt.Errorf("Minecraft command contains unknown event variable %s", match[0])
		}
	}
	if err := validateMinecraftFreeTextPlacement(fields); err != nil {
		return "", err
	}
	for key := range replacements {
		replacements[key] = values[key]
	}
	var err error
	replacements["username"], err = safeMinecraftToken(replacements["username"], 64)
	if err != nil {
		return "", fmt.Errorf("username: %w", err)
	}
	if count := strings.TrimSpace(replacements["giftcount"]); count != "" {
		parsed, parseErr := strconv.ParseUint(count, 10, 31)
		if parseErr != nil {
			return "", errors.New("giftcount must be a non-negative integer")
		}
		replacements["giftcount"] = strconv.FormatUint(parsed, 10)
	}
	if amount := strings.TrimSpace(replacements["amount"]); amount != "" {
		parsed, parseErr := strconv.ParseUint(amount, 10, 63)
		if parseErr != nil {
			return "", errors.New("amount must be a non-negative integer")
		}
		replacements["amount"] = strconv.FormatUint(parsed, 10)
	}
	replacements["currency"], err = safeMinecraftToken(replacements["currency"], 16)
	if err != nil {
		return "", fmt.Errorf("currency: %w", err)
	}
	replacements["comment"], err = safeMinecraftMessage(replacements["comment"], 256)
	if err != nil {
		return "", fmt.Errorf("comment: %w", err)
	}
	replacements["message"], err = safeMinecraftMessage(replacements["message"], 256)
	if err != nil {
		return "", fmt.Errorf("message: %w", err)
	}
	for _, key := range []string{"nickname", "donator", "giftname"} {
		if messageCommand {
			replacements[key], err = safeMinecraftMessage(replacements[key], 256)
		} else {
			replacements[key], err = safeMinecraftToken(replacements[key], 128)
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}
	}
	command = minecraftTemplateVariable.ReplaceAllStringFunc(command, func(token string) string {
		return replacements[token[1:len(token)-1]]
	})
	return strings.TrimSpace(command), nil
}

func minecraftCommandBase(field string) string {
	field = strings.ToLower(strings.TrimPrefix(field, "/"))
	if namespace := strings.LastIndexByte(field, ':'); namespace >= 0 {
		if field[:namespace] != "minecraft" {
			return ""
		}
		return field[namespace+1:]
	}
	return field
}

func validateMinecraftFreeTextPlacement(fields []string) error {
	hasFreeText := false
	for _, field := range fields {
		if containsMinecraftFreeTextVariable(field) {
			hasFreeText = true
			break
		}
	}
	if !hasFreeText {
		return nil
	}

	root := minecraftCommandBase(fields[0])
	messageStart := 1
	if root == "msg" || root == "tell" || root == "w" {
		messageStart++
	}
	if _, supported := minecraftMessageCommands[root]; !supported || messageStart >= len(fields) {
		return errors.New("Minecraft {comment}, {donator}, and {message} variables are only allowed as text in say, me, msg, tell, or w commands")
	}
	for index := 0; index < messageStart; index++ {
		if containsMinecraftFreeTextVariable(fields[index]) {
			return errors.New("Minecraft {comment}, {donator}, and {message} variables cannot alter command arguments or structure")
		}
	}
	return nil
}

func containsMinecraftFreeTextVariable(value string) bool {
	return strings.Contains(value, "{comment}") || strings.Contains(value, "{donator}") || strings.Contains(value, "{message}")
}

func rejectMinecraftControlCharacters(value string) error {
	for _, character := range value {
		if unicode.IsControl(character) {
			return errors.New("line breaks and control characters are not allowed")
		}
	}
	return nil
}

func safeMinecraftMessage(value string, maximum int) (string, error) {
	value = strings.TrimSpace(value)
	if err := rejectMinecraftControlCharacters(value); err != nil {
		return "", err
	}
	characters := []rune(value)
	if len(characters) > maximum {
		return "", fmt.Errorf("value exceeds %d characters", maximum)
	}
	return value, nil
}

func safeMinecraftToken(value string, maximum int) (string, error) {
	value = strings.TrimSpace(value)
	if err := rejectMinecraftControlCharacters(value); err != nil {
		return "", err
	}
	characters := []rune(value)
	if len(characters) > maximum {
		return "", fmt.Errorf("value exceeds %d characters", maximum)
	}
	var result strings.Builder
	for _, character := range characters {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == '_' || character == '-' || character == '.' {
			result.WriteRune(character)
		} else {
			result.WriteByte('_')
		}
	}
	return result.String(), nil
}
