package common

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
)

// ISO8601Duration is a flag value for a ISO 8601 duration.
type ISO8601Duration engine.ISO8601Duration

func (v *ISO8601Duration) Set(s string) error {
	d, err := engine.NewISO8601Duration(s)
	if err != nil {
		return err
	}

	*v = ISO8601Duration(d)
	return nil
}

func (v ISO8601Duration) String() string {
	return engine.ISO8601Duration(v).String()
}

func (v ISO8601Duration) Type() string {
	return "iso8601Duration"
}

// Partition is a flag value for an engine partition.
type Partition engine.Partition

func (v *Partition) Set(s string) error {
	p, err := engine.NewPartition(s)
	if err != nil {
		return err
	}

	*v = Partition(p)
	return nil
}

func (v Partition) String() string {
	return "" // no default in usage
}

func (v Partition) Type() string {
	return "partition"
}

// TagMap is a flag value for a mapping between tag name and value.
type TagMap map[string]string

func (v TagMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) == 2 {
		v[split[0]] = split[1]
	} else {
		v[split[0]] = ""
	}
	return nil
}

func (v TagMap) String() string {
	return "" // no default in usage
}

func (v TagMap) Tags() []engine.Tag {
	tags := make([]engine.Tag, 0, len(v))
	for name, value := range v {
		tags = append(tags, engine.Tag{
			Name:  name,
			Value: value,
		})
	}

	slices.SortFunc(tags, func(a engine.Tag, b engine.Tag) int {
		return strings.Compare(a.Name, b.Name)
	})

	return tags
}

func (v TagMap) Type() string {
	return "name=value"
}

// Time is a flag value for a RFC 3339 formatted timestamp.
type Time time.Time

func (v *Time) Set(s string) error {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return err
	}

	*v = Time(t)
	return nil
}

func (v Time) String() string {
	return "" // no default in usage
}

func (v Time) Time() time.Time {
	return time.Time(v)
}

func (v Time) Type() string {
	return "time"
}

// VariableBpmnElementIdMap is a flag value for a mapping between variable name and BPMN element ID.
type VariableBpmnElementIdMap map[string]string

func (v VariableBpmnElementIdMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) == 2 {
		v[split[0]] = split[1]
	} else {
		v[split[0]] = ""
	}
	return nil
}

func (v VariableBpmnElementIdMap) String() string {
	return "" // no default in usage
}

func (v VariableBpmnElementIdMap) Type() string {
	return "name=bpmnElementId"
}

// VariableEncodingMap is a flag value for a mapping between variable name and encoding.
type VariableEncodingMap map[string]string

func (v VariableEncodingMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("variable %s: encoding is not set", split[0])
	}

	v[split[0]] = split[1]
	return nil
}

func (v VariableEncodingMap) String() string {
	return "" // no default in usage
}

func (v VariableEncodingMap) Type() string {
	return "name=encoding"
}

// VariableEncryptedMap is a flag value for a mapping between variable name and encrypted flag.
type VariableEncryptedMap map[string]string

func (v VariableEncryptedMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("variable %s: encrypted is not set", split[0])
	}

	v[split[0]] = split[1]
	return nil
}

func (v VariableEncryptedMap) String() string {
	return "" // no default in usage
}

func (v VariableEncryptedMap) Type() string {
	return "name=encrypted"
}

// VariableValueMap is a flag value for a mapping between variable name and value.
type VariableValueMap map[string]string

func (v VariableValueMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) == 2 {
		v[split[0]] = split[1]
	} else {
		v[split[0]] = ""
	}
	return nil
}

func (v VariableValueMap) String() string {
	return "" // no default in usage
}

func (v VariableValueMap) Type() string {
	return "name=value"
}
