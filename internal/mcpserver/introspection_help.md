Search first, then fetch only the types you need; never pull the whole schema.
  graphql_introspection(query="user ban", before=1, after=3)   grep the SDL; each hit names its type and the path to it
  graphql_introspection(types=["Query"])                      full definitions, up to five types; this is how a root's fields come

Entry points:
