// Package flow provides OVS flow parsing capabilities.
package flow

// Section represents a section of a flow (e.g., match, actions).
type Section struct {
	Name   string      // Name of the section
	Pos    int         // Position within the overall flow string
	String string      // Section string
	Data   []*KeyValue // Parsed data of the section
	IsList bool        // Whether the key-values shall be expressed as a list
}

// NewSection creates a new Section.
func NewSection(name string, pos int, str string, data []*KeyValue, isList bool) *Section {
	return &Section{
		Name:   name,
		Pos:    pos,
		String: str,
		Data:   data,
		IsList: isList,
	}
}

// Dict returns the section as a dictionary.
func (s *Section) Dict() map[string]interface{} {
	return map[string]interface{}{
		s.Name: s.FormatData(),
	}
}

// FormatData returns the section's key-values formatted in a dictionary or list.
func (s *Section) FormatData() interface{} {
	if s.IsList {
		result := make([]map[string]interface{}, 0, len(s.Data))
		for _, kv := range s.Data {
			result = append(result, map[string]interface{}{kv.Key: kv.Value})
		}
		return result
	}
	result := make(map[string]interface{})
	for _, kv := range s.Data {
		result[kv.Key] = kv.Value
	}
	return result
}

// Get returns the value for a key in the section.
func (s *Section) Get(key string) (interface{}, bool) {
	for _, kv := range s.Data {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

// Flow represents a parsed OVS flow.
type Flow struct {
	sections []*Section  // List of sections that comprise the flow
	orig     string      // Original flow string
	id       interface{} // Optional identifier
}

// NewFlow creates a new Flow.
func NewFlow(sections []*Section, orig string, id interface{}) *Flow {
	return &Flow{
		sections: sections,
		orig:     orig,
		id:       id,
	}
}

// ID returns the flow ID.
func (f *Flow) ID() interface{} {
	return f.id
}

// Sections returns all sections.
func (f *Flow) Sections() []*Section {
	return f.sections
}

// Orig returns the original flow string.
func (f *Flow) Orig() string {
	return f.orig
}

// Section returns a section by name.
func (f *Flow) Section(name string) *Section {
	for _, s := range f.sections {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// Dict returns the flow information as a dictionary.
func (f *Flow) Dict() map[string]interface{} {
	result := map[string]interface{}{
		"orig": f.orig,
	}
	for _, section := range f.sections {
		for k, v := range section.Dict() {
			result[k] = v
		}
	}
	return result
}

// Match returns the match section data.
func (f *Flow) Match() map[string]interface{} {
	s := f.Section("match")
	if s == nil {
		return nil
	}
	data, ok := s.FormatData().(map[string]interface{})
	if !ok {
		return nil
	}
	return data
}

// Actions returns the actions section data.
func (f *Flow) Actions() []map[string]interface{} {
	s := f.Section("actions")
	if s == nil {
		return nil
	}
	data, ok := s.FormatData().([]map[string]interface{})
	if !ok {
		return nil
	}
	return data
}

// Info returns the info section data.
func (f *Flow) Info() map[string]interface{} {
	s := f.Section("info")
	if s == nil {
		return nil
	}
	data, ok := s.FormatData().(map[string]interface{})
	if !ok {
		return nil
	}
	return data
}

// Get returns a value from a specific section.
func (f *Flow) Get(section, key string) (interface{}, bool) {
	s := f.Section(section)
	if s == nil {
		return nil, false
	}
	return s.Get(key)
}

// GetMatch returns a value from the match section.
func (f *Flow) GetMatch(key string) (interface{}, bool) {
	return f.Get("match", key)
}

// GetInfo returns a value from the info section.
func (f *Flow) GetInfo(key string) (interface{}, bool) {
	return f.Get("info", key)
}
