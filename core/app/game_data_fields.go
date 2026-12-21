package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// normalizeGameDataFields validates and normalizes the standard game fields
// written through AddGameData by the System UI and themes. Only the provided
// keys are validated; omitted fields stay unchanged and JSON null clears an
// optional field.
func normalizeGameDataFields(fields map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if len(fields) == 0 {
		return fields, nil
	}
	normalized := make(map[string]json.RawMessage, len(fields)+2)
	for key, value := range fields {
		normalized[key] = value
	}

	if raw, ok := fields["name"]; ok {
		name, err := stringGameField("name", raw, false)
		if err != nil {
			return nil, err
		}
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			return nil, fmt.Errorf("game name cannot be empty")
		}
		if utf8.RuneCountInString(name) > 300 {
			return nil, fmt.Errorf("game name must be at most 300 characters")
		}
		normalized["name"] = marshalGameField(name)
		if _, explicit := fields["sorting_name"]; !explicit {
			normalized["sorting_name"] = marshalGameField(name)
		}
	}

	if raw, ok := fields["description"]; ok {
		value, err := stringGameField("description", raw, true)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > 20000 {
			return nil, fmt.Errorf("synopsis must be at most 20,000 characters")
		}
		normalized["description"] = marshalGameField(value)
	}

	if raw, ok := fields["version"]; ok {
		value, err := stringGameField("version", raw, true)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > 100 {
			return nil, fmt.Errorf("version must be at most 100 characters")
		}
		normalized["version"] = marshalGameField(value)
	}

	if raw, ok := fields["trailer_url"]; ok {
		value, err := stringGameField("trailer_url", raw, true)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if value != "" {
			parsed, parseErr := url.Parse(value)
			if parseErr != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || len(value) > 500 {
				return nil, fmt.Errorf("provide a valid http(s) trailer URL")
			}
		}
		normalized["trailer_url"] = marshalGameField(value)
	}

	if raw, ok := fields["release_date"]; ok {
		value, err := stringGameField("release_date", raw, true)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if value == "" {
			normalized["release_date"] = json.RawMessage("null")
			if _, explicit := fields["release_year"]; !explicit {
				normalized["release_year"] = json.RawMessage("0")
			}
		} else {
			parsed, parseErr := time.Parse("2006-01-02", value)
			if parseErr != nil {
				return nil, fmt.Errorf("invalid release date; use YYYY-MM-DD")
			}
			normalized["release_date"] = marshalGameField(value)
			if _, explicit := fields["release_year"]; !explicit {
				normalized["release_year"] = marshalGameField(parsed.Year())
			}
		}
	}

	if raw, ok := fields["last_activity"]; ok {
		value, err := stringGameField("last_activity", raw, true)
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if value == "" {
			normalized["last_activity"] = json.RawMessage("null")
		} else {
			parsed, parseErr := parseLastActivity(value)
			if parseErr != nil {
				return nil, fmt.Errorf("invalid last played date and time")
			}
			normalized["last_activity"] = marshalGameField(parsed.Format(time.RFC3339Nano))
		}
	}

	for _, key := range []string{"critic_score", "community_score", "user_score"} {
		raw, ok := fields[key]
		if !ok {
			continue
		}
		if isGameFieldNull(raw) {
			normalized[key] = raw
			continue
		}
		var score int
		if err := json.Unmarshal(raw, &score); err != nil {
			return nil, fmt.Errorf("game field %q must be an integer", key)
		}
		if score < 0 || score > 100 {
			normalized[key] = json.RawMessage("null")
			continue
		}
		normalized[key] = raw
	}

	for _, key := range []string{"genres", "developers", "publishers", "platforms", "tags", "categories", "features"} {
		raw, ok := fields[key]
		if !ok {
			continue
		}
		values := []string{}
		if !isGameFieldNull(raw) {
			if err := json.Unmarshal(raw, &values); err != nil {
				return nil, fmt.Errorf("game field %q must be a list of strings", key)
			}
			values = cleanGameFieldList(values)
		}
		normalized[key] = marshalGameField(values)
	}

	return normalized, nil
}

func stringGameField(key string, raw json.RawMessage, allowNull bool) (string, error) {
	if isGameFieldNull(raw) {
		if allowNull {
			return "", nil
		}
		return "", fmt.Errorf("game name cannot be empty")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("game field %q must be a string", key)
	}
	return value, nil
}

func parseLastActivity(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		var parsed time.Time
		var err error
		if layout == time.RFC3339Nano {
			parsed, err = time.Parse(layout, value)
		} else {
			parsed, err = time.ParseInLocation(layout, value, time.Local)
		}
		if err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid last played date and time")
}

func cleanGameFieldList(values []string) []string {
	if len(values) > 50 {
		values = values[:50]
	}
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.Join(strings.Fields(value), " ")
		if value == "" || utf8.RuneCountInString(value) > 200 {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, value)
	}
	return result
}

func marshalGameField(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func isGameFieldNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
