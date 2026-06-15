package db

type IdentityCategory struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Builtin bool   `json:"builtin"`
}

func DefaultIdentityCategories() []IdentityCategory {
	return []IdentityCategory{
		{Value: "child", Label: "孩子", Builtin: true},
		{Value: "family", Label: "家人", Builtin: true},
		{Value: "stranger", Label: "陌生人", Builtin: true},
		{Value: "unknown", Label: "未分类", Builtin: true},
	}
}

func NormalizeIdentityCategories(raw interface{}) []IdentityCategory {
	defaults := DefaultIdentityCategories()
	byValue := map[string]IdentityCategory{}
	for _, item := range defaults {
		byValue[item.Value] = item
	}

	customs := make([]IdentityCategory, 0)
	for _, item := range coerceIdentityCategories(raw) {
		if item.Value == "" {
			continue
		}
		if _, ok := byValue[item.Value]; ok {
			item.Builtin = true
			byValue[item.Value] = item
			continue
		}
		customs = append(customs, item)
	}

	result := make([]IdentityCategory, 0, len(defaults)+len(customs))
	for _, item := range defaults {
		if next, ok := byValue[item.Value]; ok {
			if next.Label == "" {
				next.Label = item.Label
			}
			next.Builtin = true
			result = append(result, next)
			continue
		}
		result = append(result, item)
	}
	result = append(result, customs...)
	return result
}

func coerceIdentityCategories(raw interface{}) []IdentityCategory {
	switch values := raw.(type) {
	case []IdentityCategory:
		return values
	case []map[string]interface{}:
		items := make([]IdentityCategory, 0, len(values))
		for _, item := range values {
			items = append(items, IdentityCategory{
				Value:   categoryStringValue(item["value"]),
				Label:   categoryStringValue(item["label"]),
				Builtin: categoryBoolValue(item["builtin"]),
			})
		}
		return items
	case []interface{}:
		items := make([]IdentityCategory, 0, len(values))
		for _, rawItem := range values {
			item, ok := rawItem.(map[string]interface{})
			if !ok {
				continue
			}
			items = append(items, IdentityCategory{
				Value:   categoryStringValue(item["value"]),
				Label:   categoryStringValue(item["label"]),
				Builtin: categoryBoolValue(item["builtin"]),
			})
		}
		return items
	default:
		return nil
	}
}

func categoryStringValue(value interface{}) string {
	if str, ok := value.(string); ok {
		return str
	}
	return ""
}

func categoryBoolValue(value interface{}) bool {
	if flag, ok := value.(bool); ok {
		return flag
	}
	return false
}
