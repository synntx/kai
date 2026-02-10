package llm

type Args map[string]any

func (a Args) String(key string) (string, error) {
	v, ok := a[key]
	if !ok {
		return "", ErrInvalidArgsf("%s is required", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", ErrInvalidArgsf("%s must be a string", key)
	}
	return s, nil
}

func (a Args) StringOr(key string, defaultVal string) string {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	s, ok := v.(string)
	if !ok {
		return defaultVal
	}
	return s
}

func (a Args) Int(key string) (int, error) {
	v, ok := a[key]
	if !ok {
		return 0, ErrInvalidArgsf("%s is required", key)
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case float64:
		return int(n), nil
	case int64:
		return int(n), nil
	default:
		return 0, ErrInvalidArgsf("%s must be an integer", key)
	}
}

func (a Args) IntOr(key string, defaultVal int) int {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	default:
		return defaultVal
	}
}

func (a Args) Float(key string) (float64, error) {
	v, ok := a[key]
	if !ok {
		return 0, ErrInvalidArgsf("%s is required", key)
	}
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	default:
		return 0, ErrInvalidArgsf("%s must be a number", key)
	}
}

func (a Args) FloatOr(key string, defaultVal float64) float64 {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return defaultVal
	}
}

func (a Args) Bool(key string) (bool, error) {
	v, ok := a[key]
	if !ok {
		return false, ErrInvalidArgsf("%s is required", key)
	}
	b, ok := v.(bool)
	if !ok {
		return false, ErrInvalidArgsf("%s must be a boolean", key)
	}
	return b, nil
}

func (a Args) BoolOr(key string, defaultVal bool) bool {
	v, ok := a[key]
	if !ok {
		return defaultVal
	}
	b, ok := v.(bool)
	if !ok {
		return defaultVal
	}
	return b
}

func (a Args) StringSlice(key string) ([]string, error) {
	v, ok := a[key]
	if !ok {
		return nil, ErrInvalidArgsf("%s is required", key)
	}
	slice, ok := v.([]any)
	if !ok {
		return nil, ErrInvalidArgsf("%s must be an array", key)
	}
	result := make([]string, len(slice))
	for i, item := range slice {
		s, ok := item.(string)
		if !ok {
			return nil, ErrInvalidArgsf("%s[%d] must be a string", key, i)
		}
		result[i] = s
	}
	return result, nil
}

func (a Args) StringSliceOr(key string, defaultVal []string) []string {
	result, err := a.StringSlice(key)
	if err != nil {
		return defaultVal
	}
	return result
}

func (a Args) Map(key string) (Args, error) {
	v, ok := a[key]
	if !ok {
		return nil, ErrInvalidArgsf("%s is required", key)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, ErrInvalidArgsf("%s must be an object", key)
	}
	return Args(m), nil
}

func (a Args) MapOr(key string) Args {
	v, ok := a[key]
	if !ok {
		return Args{}
	}
	m, ok := v.(map[string]any)
	if !ok {
		return Args{}
	}
	return Args(m)
}

func (a Args) Has(key string) bool {
	_, ok := a[key]
	return ok
}
