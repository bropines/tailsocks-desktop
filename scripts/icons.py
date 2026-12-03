#!/usr/bin/env python3
"""Make the app's icons in packaging/icon from those of the Android app.

    TAILSOCKS_ANDROID=PATH scripts/icons.py

It only reads the commit in patches/core.env, never the working folder of the
Android repository (default: ../tailsocks). It needs macOS, whose sips turns an
SVG into a PNG. The results are in this repository, so only a change of the
icons needs this script.
"""
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
from xml.sax.saxutils import quoteattr

REPO = pathlib.Path(__file__).resolve().parent.parent
OUT = REPO / "packaging" / "icon"
DRAWABLE = "app/src/main/res/drawable/"
# As in Android's AppIcons.kt, and in the order of its picker.
IDS = """fox_sock flat_curl line_tail pixel_sock pixel_fox sleepy_fox facet_fox sock_thief mesh_paw
stocking pumpkin knit hex_tile""".split()
DEFAULT = IDS[0]
A = "{http://schemas.android.com/apk/res/android}"
AAPT = "{http://schemas.android.com/aapt}"

# Android shows the middle 72 of the 108 units of both layers. Here that is a
# square with round corners, and some free space around it.
SIZE, EDGE, ROUND, SEEN, ALL = 100, 8, 20, 72, 108


def color(value):
    """Android's #AARRGGBB, as a colour and its opacity."""
    if not re.fullmatch(r"#(?:[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})", value):
        sys.exit(f"icons.py: the colour {value!r} is not known")
    opacity = int(value[1:3], 16) / 255 if len(value) == 9 else 1
    return "#" + value[-6:], f"{opacity:.4g}"


class Layer:
    def __init__(self, name, text):
        self.name, self.defs, self.body = name, [], []
        root = ET.fromstring(text)
        size = (root.get(A + "viewportWidth"), root.get(A + "viewportHeight"))
        if root.tag != "vector" or [float(n) for n in size] != [ALL, ALL]:
            sys.exit(f"icons.py: {name} is not a vector of {ALL} by {ALL}: {size}")
        self.add(root)

    def attributes(self, element, known):
        """Fails for what this script would leave out."""
        unknown = {key for key in element.attrib if key.replace(A, "") not in known}
        if unknown:
            sys.exit(f"icons.py: {self.name}: <{element.tag}> has {unknown}")
        return {key.replace(A, ""): value for key, value in element.attrib.items()}

    def add(self, parent):
        for element in parent:
            if element.tag == "group":
                a = self.attributes(element, {"scaleX", "scaleY", "translateX", "translateY"})
                move = f"translate({a.get('translateX', 0)} {a.get('translateY', 0)})"
                self.body.append(f'<g transform="{move} scale({a.get("scaleX", 1)} {a.get("scaleY", 1)})">')
                self.add(element)
                self.body.append("</g>")
            elif element.tag == "path":
                self.path(element)
            else:
                sys.exit(f"icons.py: {self.name} has <{element.tag}>")

    def path(self, element):
        a = self.attributes(element, {"pathData", "fillColor", "fillType", "strokeColor", "strokeWidth",
                                      "strokeLineCap", "strokeLineJoin"})
        out = {"d": a["pathData"], "fill": "none"}
        for kind in ("fill", "stroke"):
            if kind + "Color" in a:
                out[kind], out[kind + "-opacity"] = color(a[kind + "Color"])
        for mine, theirs in (("stroke-width", "strokeWidth"), ("stroke-linecap", "strokeLineCap"),
                             ("stroke-linejoin", "strokeLineJoin")):
            if theirs in a:
                out[mine] = a[theirs]
        if "stroke" in out:
            out.setdefault("stroke-width", "0") # Android's default, not SVG's
        if "fillType" in a:
            out["fill-rule"] = a["fillType"].lower()
        for inner in element:
            name = (inner.get("name") or "").replace("android:", "")
            if inner.tag != AAPT + "attr" or name not in ("fillColor", "strokeColor") or len(inner) != 1:
                sys.exit(f"icons.py: {self.name}: a path has {inner.tag} {name}")
            kind = name.removesuffix("Color")
            out[kind] = f"url(#{self.gradient(inner[0])})"
            out.pop(kind + "-opacity", None)
        self.body.append("<path " + " ".join(f"{k}={quoteattr(v)}" for k, v in out.items()) + "/>")

    def gradient(self, element):
        if element.tag != "gradient":
            sys.exit(f"icons.py: {self.name} has <{element.tag}> as a colour")
        a = self.attributes(element, {"type", "startX", "startY", "endX", "endY", "centerX", "centerY",
                                      "gradientRadius"})
        name = f"{self.name}-{len(self.defs)}"
        if a.get("type", "linear") == "linear":
            kind = "linearGradient"
            where = {"x1": a["startX"], "y1": a["startY"], "x2": a["endX"], "y2": a["endY"]}
        elif a["type"] == "radial":
            kind = "radialGradient"
            where = {"cx": a["centerX"], "cy": a["centerY"], "r": a["gradientRadius"]}
        else:
            sys.exit(f"icons.py: {self.name} has a gradient of the type {a['type']}")
        stops = []
        for item in element:
            stop = self.attributes(item, {"color", "offset"})
            rgb, opacity = color(stop["color"])
            stops.append(f'<stop offset="{stop["offset"]}" stop-color="{rgb}" stop-opacity="{opacity}"/>')
        position = " ".join(f'{k}="{v}"' for k, v in where.items())
        self.defs.append(f'<{kind} id="{name}" gradientUnits="userSpaceOnUse" {position}>{"".join(stops)}</{kind}>')
        return name


def svg(layers):
    side = SIZE - 2 * EDGE
    scale, hidden = side / SEEN, (ALL - SEEN) / 2
    body = "\n".join("\n".join(layer.body) for layer in layers)
    defs = "\n".join("\n".join(layer.defs) for layer in layers if layer.defs)
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 {SIZE} {SIZE}">
<defs>
<clipPath id="shape"><rect x="{EDGE}" y="{EDGE}" width="{side}" height="{side}" rx="{ROUND}"/></clipPath>
{defs}
</defs>
<g clip-path="url(#shape)"><g transform="translate({EDGE} {EDGE}) scale({scale:.6f}) translate(-{hidden:g} -{hidden:g})">
{body}
</g></g>
</svg>
"""


def png(source, size, target):
    with tempfile.TemporaryDirectory() as tmp:
        big = pathlib.Path(tmp) / "big.png"
        run = lambda *args: subprocess.run(["sips", *map(str, args)], check=True, capture_output=True)
        run("-s", "format", "png", source, "--out", big)
        run("-z", size, size, big, "--out", target)


def main():
    android = pathlib.Path(os.environ.get("TAILSOCKS_ANDROID") or REPO.parent / "tailsocks")
    commit = re.search(r"^ANDROID_COMMIT=([0-9a-f]{40})$", (REPO / "patches/core.env").read_text(), re.M)[1]

    def layer(name, which):
        prefix = "" if name == DEFAULT else name + "_"
        path = f"{DRAWABLE}ic_launcher_{prefix}{which}.xml"
        shown = subprocess.run(["git", "-C", android, "show", f"{commit}:{path}"], check=True, capture_output=True)
        return Layer(f"{name}-{which}", shown.stdout.decode())

    OUT.mkdir(parents=True, exist_ok=True)
    for name in IDS:
        source = OUT / f"{name}.svg"
        source.write_text(svg([layer(name, "background"), layer(name, "foreground")]))
        png(source, 256, OUT / f"{name}.png")
    png(OUT / f"{DEFAULT}.svg", 1024, OUT / "1024.png")
    print(f"{len(IDS)} icons of Android {commit[:8]} are in {OUT}")


main()
