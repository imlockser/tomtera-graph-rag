from . import tools  # noqa: F401
from .app import mcp

if __name__ == "__main__":
    mcp.run(transport="http")
