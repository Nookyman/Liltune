"""MusicClient talks to the netease Go core over its local HTTP API.

The SDK is deliberately dependency-free (urllib only). It never spawns a
browser or a player itself — all state and actions flow through the Go core, so
a Python caller shares the exact same session and playback state as the
terminal UI (whatever mode it runs in: browser or api).
"""

import json
import urllib.error
import urllib.request

from .exceptions import MusicError

DEFAULT_ADDRESS = "127.0.0.1:8899"


class MusicClient:
    """Client for the netease core HTTP API."""

    def __init__(self, address=DEFAULT_ADDRESS, timeout=60):
        self.base = "http://" + address.rstrip("/")
        self.timeout = timeout

    # -- low-level ---------------------------------------------------------
    def _get(self, path):
        req = urllib.request.Request(self.base + path)
        return self._do(req)

    def _post(self, path, payload):
        data = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(
            self.base + path,
            data=data,
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        return self._do(req)

    def _do(self, req):
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                body = json.loads(resp.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            raw = exc.read().decode("utf-8", "replace")
            try:
                body = json.loads(raw)
            except ValueError:
                raise MusicError(raw) from exc
            raise MusicError(body.get("error", raw)) from exc
        except urllib.error.URLError as exc:
            raise MusicError(
                "cannot reach netease core at %s: %s" % (self.base, exc.reason)
            ) from exc

        if not body.get("ok", True):
            raise MusicError(body.get("error", "unknown error"))
        return body.get("data")

    # -- raw command pass-through -----------------------------------------
    def command(self, cmd):
        """Run any slash command (e.g. ``/search 晴天``) and return its message."""
        return self._post("/api/command", {"command": cmd})

    # -- structured endpoints ---------------------------------------------
    def search(self, keyword):
        """Search and return a list of song dicts (id/name/artists/album)."""
        import urllib.parse

        return self._get("/api/search?q=" + urllib.parse.quote(keyword))

    def status(self):
        """Return the current player status dict."""
        return self._get("/api/status")

    def lyrics(self):
        """Return the current lyric lines."""
        return self._get("/api/lyrics")

    def playlist(self):
        """Return the current queue as a list of song dicts."""
        return self._get("/api/playlist")

    def health(self):
        """Return the health/version string."""
        return self._get("/api/health")

    # -- convenience actions ----------------------------------------------
    def login(self, account=None, password=None):
        if account and password:
            return self.command("/login %s %s" % (account, password))
        return self.command("/login")

    def play(self, index=1):
        return self.command("/play %d" % index)

    def pause(self):
        return self.command("/pause")

    def resume(self):
        return self.command("/resume")

    def stop(self):
        return self.command("/stop")

    def next(self):
        return self.command("/next")

    def previous(self):
        return self.command("/previous")

    def mode(self, name):
        return self.command("/mode %s" % name)

    def add(self, index):
        return self.command("/add %d" % index)
