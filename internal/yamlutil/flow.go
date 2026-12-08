package yamlutil

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v3"
)

func MarshalFlow(v any) (b []byte, err error) {
	defer func() {
		// go-yaml panics on invalid input, such as a func(), instead of returning error
		if r := recover(); r != nil {
			err = fmt.Errorf("marshal yaml: %v", r)
		}
	}()
	var node yaml.Node
	if err := node.Encode(v); err != nil {
		return nil, err
	}
	node.Style |= yaml.FlowStyle
	// cant realistically fail, as we already successfully encoded it above
	b, _ = yaml.Marshal(&node)
	return bytes.TrimSpace(b), nil
}
