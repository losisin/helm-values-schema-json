package pkg

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
	"go.yaml.in/yaml/v3"
)

// notInferredCauses lists the annotations that can turn off inferring a schema,
// used in the warning logs.
const notInferredCauses = `"infer: false", "$ref", or "itemRef"`

func checkForInvalidInfer(ctx context.Context, parent, ptr Ptr, valNode *yaml.Node) error {
	switch valNode.Kind {
	case yaml.MappingNode:
		for keyNode, childValNode := range yamlutil.Pairs(valNode) {
			if err := checkForInvalidInferChild(ctx, parent, ptr.Prop(keyNode.Value), keyNode, childValNode); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, itemNode := range valNode.Content {
			if err := checkForInvalidInferChild(ctx, parent, ptr.Item(i), nil, itemNode); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkForInvalidInferChild(ctx context.Context, parent, ptr Ptr, keyNode, valNode *yaml.Node) error {
	comments, _ := getComments(keyNode, valNode, false)
	var ignored []string
	for annot := range splitCommentsByParts(comments) {
		if annot.Key == "infer" {
			var infer bool
			if err := processBoolComment(&infer, annot.Value); err != nil {
				return fmt.Errorf("%s: parse @schema comments: infer: %w", ptr, err)
			}
			if infer {
				return fmt.Errorf("%s: parse @schema comments: infer: cannot infer the schema inside %s, as it is not inferred due to %s", ptr, parent, notInferredCauses)
			}
		}
		ignored = append(ignored, annot.Key)
	}
	if len(ignored) > 0 {
		msg := fmt.Sprintf(`ignoring "# @schema %s" annotations, as the schema of %s is not inferred due to %s`, strings.Join(ignored, "; "), parent, notInferredCauses)
		clilog.FromContext(ctx).WarnContext(ctx, "", "ptr", ptr.String(), "error", errors.New(msg))
	}
	return checkForInvalidInfer(ctx, parent, ptr, yamlutil.ResolveAlias(valNode))
}
