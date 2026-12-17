"""Bounded metadata probes of curated links. No media, embeds or redirects fetched."""
import datetime
import html
import json
import re
import time
from urllib.parse import urlsplit

import requests

from import_local import SOURCE

HOSTS = {
    "cses.fi": "CSES",
    "docs.python.org": "Python Software Foundation",
    "pages.cs.wisc.edu": "Remzi and Andrea Arpaci-Dusseau",
    "www.cs.uic.edu": "University of Illinois Chicago",
    "algs4.cs.princeton.edu": "Princeton University",
    "ocw.mit.edu": "MIT OpenCourseWare",
    "usaco.guide": "USACO Guide",
    "cp-algorithms.com": "Algorithms for Competitive Programming",
}


def probe(url):
    u = urlsplit(url)
    video = u.netloc == "www.youtube.com"
    if u.scheme != "https" or not (u.netloc in HOSTS or video):
        raise ValueError("unapproved resource")
    if video and (u.path != "/watch" or not re.fullmatch(r"v=[\w-]{11}", u.query, re.ASCII)):
        raise ValueError("invalid video")
    info = dict(url=url, language="en", usage="external link only",
                checked=datetime.date.today().isoformat(), available=False,
                kind="video" if video else "practice" if u.netloc == "cses.fi" else "reading")
    try:
        with requests.get("https://www.youtube.com/oembed" if video else url,
                          params={"url": url, "format": "json"} if video else None,
                          timeout=10, allow_redirects=False, stream=True) as r:
            info["http"] = r.status_code
            if r.status_code != 200:
                return info
            chunk = next(r.iter_content(65536), b"")
            if url == "https://pages.cs.wisc.edu/~remzi/OSTEP/cpu-sched.pdf":
                if chunk.startswith(b"%PDF-"):
                    info.update(title="Operating Systems: Three Easy Pieces — Scheduling: Introduction, §7.7",
                                available=True, author=HOSTS[u.netloc])
                return info
            data = chunk.decode("utf8", "replace")
            if video:
                meta = json.loads(data)
                info.update(title=meta["title"], author=meta["author_name"])
            else:
                title = re.search(r"<title[^>]*>(.*?)</title>", data, re.I | re.S)
                if not title:
                    return info
                info.update(author=HOSTS[u.netloc], title=html.unescape(" ".join(title[1].split())))
            info["available"] = bool(info["title"]) and not re.search(
                "not found|404|captcha|just a moment", info["title"], re.I)
    except (requests.RequestException, ValueError, KeyError):
        info["error"] = "metadata unavailable"
    return info


if __name__ == "__main__":
    registry = {}
    os_node = json.loads((SOURCE.parents[2] / "content/astracode-v1/os.json").read_text())
    for node in json.loads(SOURCE.read_text())["nodes"] + [os_node]:
        for resource in node["resources"]:
            link = resource["url"]
            if link not in registry:
                time.sleep(0.6)
                registry[link] = dict(probe(link), attachments=[])
            registry[link]["attachments"].append(dict(node=node["id"], objective=node["title"],
                                                       section=resource["title"]))
    print(json.dumps(list(registry.values()), indent=2, ensure_ascii=False))
