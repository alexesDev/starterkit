package mcpserver_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEveryToolRefusesAnArgumentItDoesNotKnow(t *testing.T) {
	session := connect(t, adminEnv(t))

	tools := listTools(t, session)
	require.NotEmpty(t, tools)

	for _, tool := range tools {
		t.Run(tool.Name, func(t *testing.T) {
			body, isError := call(t, session, tool.Name, map[string]any{"zz_not_an_argument": 1})

			require.True(t, isError)
			require.Contains(t, body, `unknown argument "zz_not_an_argument"`)
			require.Contains(t, body, "The call was not run.")
			require.Contains(t, body, tool.Name+" takes these arguments:")
			require.Contains(t, body, "Call "+tool.Name)

			schema, ok := tool.InputSchema.(map[string]any)
			require.True(t, ok)

			properties, ok := schema["properties"].(map[string]any)
			require.True(t, ok)

			for name, raw := range properties {
				property, isMap := raw.(map[string]any)
				require.True(t, isMap)
				require.Contains(t, body, "- "+name+" (")
				require.NotEmpty(t, property["description"], "%s.%s has no description", tool.Name, name)
			}
		})
	}
}

func TestAWrongNameIsAnsweredWithTheNearestValidOne(t *testing.T) {
	session := connect(t, adminEnv(t))

	body, isError := call(t, session, "graphql_query", map[string]any{"quey": "{ viewer { role } }"})

	require.True(t, isError)
	require.Contains(t, body, `unknown argument "quey" (did you mean query?)`)
	require.Contains(t, body, `missing required argument "query"`)
	require.Contains(t, body, "- query (string, required): the GraphQL document to run")
	require.Contains(t, body, "- variables (object, optional)")
	require.Contains(t, body, `instructions(topics=["graphql_query"])`)
}

func TestACallWithItsRealArgumentsStillRuns(t *testing.T) {
	session := connect(t, adminEnv(t))

	body, isError := call(t, session, "graphql_query", map[string]any{"query": "{ viewer { role } }"})

	require.False(t, isError)
	require.Contains(t, body, "ADMIN")
}
