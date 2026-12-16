from collections.abc import AsyncIterator
from contextlib import AsyncExitStack, asynccontextmanager

from fastmcp import FastMCP
from rdflib import Graph

from .providers.embedder import embedder
from .providers.qdrant import qdrant_search
from .settings import mcp_settings


@asynccontextmanager
async def lifespan(_: FastMCP) -> AsyncIterator[dict[str, Graph]]:
    async with AsyncExitStack() as clients:
        clients.push_async_callback(embedder.close)
        clients.push_async_callback(qdrant_search.close)

        embedder.setup()
        qdrant_search.setup()

        graph = Graph().parse(mcp_settings.ontology_path, format="turtle")
        yield {"graph": graph}


mcp = FastMCP("Local MCP", lifespan=lifespan)
