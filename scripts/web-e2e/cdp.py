import json, itertools, time, urllib.request
import websocket

class Page:
    def __init__(self, port, url):
        req = urllib.request.Request(f"http://127.0.0.1:{port}/json/new?about:blank", method="PUT")
        info = json.load(urllib.request.urlopen(req))
        self.ws = websocket.create_connection(info["webSocketDebuggerUrl"], timeout=120, suppress_origin=True)
        self.ids = itertools.count(1)
        self.logs = []
        self.call("Runtime.enable")
        self.call("Log.enable")
        self.call("Page.enable")
        self.call("Page.navigate", url=url)
        time.sleep(1.0)

    def call(self, method, **params):
        i = next(self.ids)
        self.ws.send(json.dumps({"id": i, "method": method, "params": params}))
        while True:
            m = json.loads(self.ws.recv())
            if m.get("method") == "Runtime.consoleAPICalled":
                self.logs.append(" ".join(str(a.get("value", a.get("description", ""))) for a in m["params"]["args"]))
            elif m.get("method") == "Runtime.exceptionThrown":
                self.logs.append("EXC " + json.dumps(m["params"]["exceptionDetails"])[:400])
            elif m.get("method") == "Log.entryAdded":
                self.logs.append("LOG " + m["params"]["entry"].get("text", "")[:300])
            if m.get("id") == i:
                if "error" in m:
                    raise RuntimeError(m["error"])
                return m["result"]

    def js(self, expr, timeout=60):
        r = self.call("Runtime.evaluate", expression=expr, awaitPromise=True, returnByValue=True, timeout=timeout * 1000)
        if "exceptionDetails" in r:
            raise RuntimeError(json.dumps(r["exceptionDetails"])[:600])
        return r["result"].get("value")

    def wait(self, expr, timeout=30, what=""):
        end = time.time() + timeout
        while time.time() < end:
            v = self.js(expr)
            if v:
                return v
            time.sleep(0.25)
        raise TimeoutError(f"timeout: {what or expr}\nlogs: {self.logs[-15:]}")

    def screenshot(self, path, w=420, h=860):
        self.call("Page.bringToFront")
        self.call("Emulation.setDeviceMetricsOverride", width=w, height=h, deviceScaleFactor=1, mobile=w < 600)
        time.sleep(0.4)
        import base64
        d = self.call("Page.captureScreenshot", format="png")["data"]
        open(path, "wb").write(base64.b64decode(d))
