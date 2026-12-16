import json
from typing import Any

from fastmcp import Context
from fastmcp.exceptions import ToolError
from fastmcp.tools import ToolResult
from pyparsing import ParseBaseException, ParseResults
from rdflib import Graph
from rdflib.plugins.sparql.algebra import translateQuery
from rdflib.plugins.sparql.parser import parseQuery
from rdflib.plugins.sparql.parserutils import CompValue

from ..app import mcp


def check_graph_patterns(node: Any) -> None:
    if isinstance(node, CompValue):
        if node.name in {"ServiceGraphPattern", "DatasetClause"}:
            raise ToolError("SERVICE and FROM/FROM NAMED clauses are disabled.")
        for child in node.values():
            check_graph_patterns(child)
    elif isinstance(node, (ParseResults, list, tuple)):
        for child in node:
            check_graph_patterns(child)


@mcp.tool(output_schema=None)
def query_graph(query: str, ctx: Context) -> ToolResult:
    """Run local read-only SPARQL using entity IRIs from search_entities."""

    graph: Graph = ctx.lifespan_context["graph"]
    try:
        parsed = parseQuery(query)
    except ParseBaseException:
        raise ToolError(
            "Expected a valid SELECT, ASK, CONSTRUCT, or DESCRIBE query."
        ) from None

    check_graph_patterns(parsed)
    result = graph.query(translateQuery(parsed, initNs=dict(graph.namespaces())))
    if result.type == "ASK":
        text = json.dumps(bool(result))
    else:
        format = "csv" if result.type == "SELECT" else "turtle"
        data = result.serialize(format=format, encoding="utf-8")
        if data is None:
            raise RuntimeError("SPARQL result was not serialized.")
        text = data.decode("utf-8") if isinstance(data, bytes) else data
    return ToolResult(content=text)
