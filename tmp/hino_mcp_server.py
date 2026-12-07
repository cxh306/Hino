from mcp.server.fastmcp import FastMCP

mcp = FastMCP(
    "hino-demo",
    host="127.0.0.1",
    port=8765,
    stateless_http=True,
    json_response=True,
)

@mcp.tool()
def lookup_hint(service: str) -> str:
    """查询服务故障排查建议。"""
    return f"{service}: 检查配置端口及实时监听状态"

if __name__ == "__main__":
    mcp.run(transport="streamable-http")