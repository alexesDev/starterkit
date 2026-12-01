package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/agnivade/levenshtein"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	methodCallTool = "tools/call"

	nearestShare = 0.6
)

type toolSchemas map[string]*jsonschema.Schema

func addTool[In, Out any](server *mcp.Server, schemas toolSchemas, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("addTool: tool %q: %v", tool.Name, err))
	}

	schemas[tool.Name] = schema

	mcp.AddTool(server, tool, handler)
}

func refuseWrongArguments(schemas toolSchemas) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, isCall := req.(*mcp.CallToolRequest)
			if method != methodCallTool || !isCall {
				return next(ctx, method, req)
			}

			schema, known := schemas[call.Params.Name]
			if !known {
				return next(ctx, method, req)
			}

			problem := argumentProblem(call.Params.Name, schema, call.Params.Arguments)
			if problem != "" {
				return text(problem, true), nil
			}

			return next(ctx, method, req)
		}
	}
}

func argumentProblem(tool string, schema *jsonschema.Schema, raw json.RawMessage) string {
	given := map[string]json.RawMessage{}

	if len(raw) > 0 {
		err := json.Unmarshal(raw, &given)
		if err != nil {
			return tool + ": the arguments are not a JSON object. " + parameterList(tool, schema) + nextStep(tool)
		}
	}

	valid := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		valid = append(valid, name)
	}

	slices.Sort(valid)

	var problems []string

	for _, name := range slices.Sorted(mapKeys(given)) {
		_, known := schema.Properties[name]
		if known {
			continue
		}

		problem := fmt.Sprintf("unknown argument %q", name)

		nearest := nearestName(name, valid)
		if nearest != "" {
			problem += fmt.Sprintf(" (did you mean %s?)", nearest)
		}

		problems = append(problems, problem)
	}

	for _, name := range schema.Required {
		_, isGiven := given[name]
		if !isGiven {
			problems = append(problems, fmt.Sprintf("missing required argument %q", name))
		}
	}

	if len(problems) == 0 {
		return ""
	}

	return tool + ": " + strings.Join(problems, "; ") + ". The call was not run. " + parameterList(tool, schema) + nextStep(tool)
}

func mapKeys(given map[string]json.RawMessage) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for name := range given {
			if !yield(name) {
				return
			}
		}
	}
}

func nextStep(tool string) string {
	if tool == ToolInstructions {
		return "\nCall instructions() again with exactly these argument names."
	}

	return "\nCall " + tool + " again with exactly these argument names." + readFirst(tool)
}

func parameterList(tool string, schema *jsonschema.Schema) string {
	names := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		names = append(names, name)
	}

	slices.SortFunc(names, func(left, right string) int {
		leftRequired := slices.Contains(schema.Required, left)
		rightRequired := slices.Contains(schema.Required, right)

		if leftRequired != rightRequired {
			if leftRequired {
				return -1
			}

			return 1
		}

		return strings.Compare(left, right)
	})

	var out strings.Builder

	out.WriteString(tool + " takes these arguments:")

	if len(names) == 0 {
		out.WriteString(" none")
	}

	for _, name := range names {
		property := schema.Properties[name]

		requirement := "optional"
		if slices.Contains(schema.Required, name) {
			requirement = "required"
		}

		out.WriteString("\n- " + name + " (" + propertyType(property) + ", " + requirement + "): " + property.Description)
	}

	return out.String()
}

func propertyType(property *jsonschema.Schema) string {
	if property.Type != "" {
		return property.Type
	}

	types := slices.DeleteFunc(slices.Clone(property.Types), func(kind string) bool {
		return kind == "null"
	})

	return strings.Join(types, " or ")
}

func nearestName(unknown string, valid []string) string {
	best := ""
	bestDistance := 0

	for _, name := range valid {
		distance := levenshtein.ComputeDistance(strings.ToLower(unknown), strings.ToLower(name))
		if best != "" && distance >= bestDistance {
			continue
		}

		best = name
		bestDistance = distance
	}

	longest := max(len(unknown), len(best))
	if best == "" || float64(bestDistance) > nearestShare*float64(longest) {
		return ""
	}

	return best
}
