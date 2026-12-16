"""Read-only public edge probes. No identity, no redirect following, no write traffic."""
import argparse
import http.client
import json
import socket
import ssl
import time


def probe(host, route, expected, kind):
    conn = http.client.HTTPSConnection(host, timeout=12, context=ssl.create_default_context())
    try:
        conn.request("GET", route, headers={"Accept": "text/html" if kind == "page" else "application/json"})
        response = conn.getresponse()
        if response.status != expected:
            return "FAIL HTTP " + str(response.status)
        if kind == "page":
            return "PASS" if response.headers.get_content_type() == "text/html" else "FAIL type"
        if kind == "catalog":
            body = json.loads(response.read(1024*1024))
            if not isinstance(body, dict) or body.get("error") or 'data' not in body:
                return "FAIL payload"
        return "PASS"
    finally:
        conn.close()


def safe(call):
    try:
        return call()
    except (OSError, ValueError, http.client.HTTPException) as exc:
        return "FAIL " + type(exc).__name__


def tls(host):
    with socket.create_connection((host,443),timeout=10) as sock:
        with ssl.create_default_context().wrap_socket(sock,server_hostname=host) as conn:
            seconds = ssl.cert_time_to_seconds(conn.getpeercert()["notAfter"]) - time.time()
            return "PASS" if seconds >= 7*86400 else "FAIL expires within 7 days"


def run(host):
    results = {"dns":safe(lambda: "PASS" if socket.getaddrinfo(host,443) else "FAIL"),
               "tls":safe(lambda: tls(host))}
    if set(results.values()) != {"PASS"}:
        return dict(results, edge="BLOCKED")
    for route in ("/", "/system-design", "/library/design-studio", "/membership"):
        results[route] = safe(lambda: probe(host, route, 200, "page"))
    for route in ("/problems?page=1&limit=1", "/contests?page=1&page_size=1",
                  "/learning/roadmaps?track=dsa&limit=1"):
        results[route] = safe(lambda: probe(host, "/api/v1"+route, 200, "catalog"))
    for route in ("/me","/me/learning/designs","/me/membership","/notifications","/admin/kpi/auth"):
        results[route] = safe(lambda: probe(host, "/api/v1"+route, 401, "denied"))
    return results


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("slot",choices=["s1","s2"])
    args = parser.parse_args()
    results = run({"s1":"astracode.app","s2":"staging.astracode.app"}[args.slot])
    print(json.dumps(results, indent=2))
    print("Authenticated journeys, data and cluster health require controlled acceptance separately.")
    raise SystemExit(0 if set(results.values()) == {"PASS"} else 1)
