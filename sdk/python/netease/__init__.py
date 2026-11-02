"""Python SDK for the netease terminal NetEase Cloud Music agent."""

from .client import DEFAULT_ADDRESS, MusicClient
from .exceptions import MusicError

__all__ = ["MusicClient", "MusicError", "DEFAULT_ADDRESS"]
__version__ = "0.1.0"
