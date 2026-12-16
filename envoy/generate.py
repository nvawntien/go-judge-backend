#!/usr/bin/env python3
"""Render both pinned Envoy bootstraps from the explicit public route inventory."""
import argparse
import copy
import json
from pathlib import Path
import re

import yaml

ROOT = Path(__file__).resolve().parent
JWT = "envoy.filters.http.jwt_authn"
TYPE = "type.googleapis.com/envoy.extensions.filters.http."
PORTS = {"auth-service": 8081, "problem-service": 8082, "submission-service": 8083,
         "website": 3000, "minio": 9000, "notification-service": 8084, "contest-service": 8085, "learning-service": 8086, "discussion-service": 8087, "analytics-service": 8088, "ai-service": 8087}


def metadata_permission(namespace, path, value):
    return {"metadata": {"filter": namespace, "path": [{"key": key} for key in path], "value": value}}


def authorization(protected=False):
    permissions = [metadata_permission("astracode.edge", ["sanitized"], {"bool_match": True})]
    if protected:
        for claim in ("sub", "username"):
            permissions.append(metadata_permission("envoy.filters.http.jwt_authn", ["verified", claim],
                {"string_match": {"safe_regex": {"regex": r"[^\x00-\x1f\x7f]+"}}}))
        permissions.append(metadata_permission("envoy.filters.http.jwt_authn", ["verified", "role"],
            {"string_match": {"safe_regex": {"regex": "user|moderator|admin"}}}))
        permissions.append(metadata_permission("envoy.filters.http.jwt_authn", ["verified", "iat"],
            {"double_match": {"range": {"start": 0, "end": 9007199254740992}}}))
        # Metadata numbers are doubles. Require the native propagated timestamp
        # to be an integer too, matching backend strconv.ParseInt semantics.
        permissions.append({"header": {"name": "x-token-iat", "string_match": {
            "safe_regex": {"regex": "[0-9]+"}}}})
    return {"rules": {"action": "ALLOW", "policies": {"edge_contract": {
        "permissions": [{"and_rules": {"rules": permissions}}], "principals": [{"any": True}]}}}}


def match(method, path):
    parts = re.split(r"(\{[^}]+\})", path)
    regex = "".join("[^/]+" if p.startswith("{") else re.escape(p) for p in parts)
    selector = {"safe_regex": {"regex": regex}} if "{" in path else {"path": path}
    return {**selector, "headers": [{"name": ":method", "string_match": {"exact": method}}]}


def cluster(name, production=False):
    result = {"name": name, "type": "STRICT_DNS", "connect_timeout": "2s",
            "lb_policy": "ROUND_ROBIN", "load_assignment": {"cluster_name": name,
            "endpoints": [{"lb_endpoints": [{"endpoint": {"address": {"socket_address": {
                "address": "contest-gateway-upstream" if name == "contest-service" and not production else name, "port_value": PORTS[name]}}}}]}]}}
    if name in ("learning-service", "notification-service", "discussion-service", "analytics-service"):
        cert = "/etc/learning/cert.pem" if name == "learning-service" else "/etc/envoy/secrets/notification-gateway/tls.crt"
        key = "/etc/learning/key.pem" if name == "learning-service" else "/etc/envoy/secrets/notification-gateway/tls.key"
        ca = "/etc/learning/ca.pem" if name == "learning-service" else "/etc/envoy/secrets/notification-upstream/ca.crt"
        if name in ("discussion-service", "analytics-service"):
            cert, key, ca = ["/etc/" + name.removesuffix("-service") + "/" + path for path in ("cert.pem", "key.pem", "ca.pem")]
        result["transport_socket"] = {"name": "envoy.transport_sockets.tls", "typed_config": {
            "@type": "type.googleapis.com/envoy.extensions.transport_sockets.tls.v3.UpstreamTlsContext",
            "sni": name, "common_tls_context": {
                "tls_params": {"tls_minimum_protocol_version": "TLSv1_2"},
                "tls_certificates": [{"certificate_chain": {"filename": cert},
                                      "private_key": {"filename": key}}],
                "validation_context": {"trusted_ca": {"filename": ca},
                    "match_typed_subject_alt_names": [{"san_type": "DNS", "matcher": {"exact": name}}]}}}}
        if name in ("discussion-service", "analytics-service"):
            context = result["transport_socket"]["typed_config"]["common_tls_context"]
            context["tls_params"] = {"tls_minimum_protocol_version": "TLSv1_3",
                                     "tls_maximum_protocol_version": "TLSv1_3"}
    return result


def access_logs():
    # Three fixed severity branches keep gateway records in the frozen schema
    # without logging raw methods, paths, identities or dependency messages.
    def status_filter(op, value):
        return {"status_code_filter": {"comparison": {"op": op, "value": {"default_value": value, "runtime_key": "edge.log_status_" + str(value)}}}}
    branches = [
        ("error", status_filter("GE", 500)),
        ("warn", status_filter("EQ", 429)),
        ("info", {"and_filter": {"filters": [status_filter("LE", 499), {"or_filter": {"filters": [status_filter("LE", 428), status_filter("GE", 430)]}}]}}),
    ]
    # Probe success suppression belongs to Go service health. /envoy-health is
    # an edge-local diagnostic route; do not change its existing behavior.
    return [{"name": "envoy.access_loggers.stdout", "filter": filter_, "typed_config": {
        "@type": "type.googleapis.com/envoy.extensions.access_loggers.stream.v3.StdoutAccessLog",
        "log_format": {"json_format": {
            "timestamp": "%START_TIME(%Y-%m-%dT%H:%M:%S.%9fZ)%", "level": level,
            "service": "envoy", "environment": "unknown", "version": "unknown",
            "event": "http.request.completed", "message": "HTTP request completed",
            "http_route": "%ROUTE_NAME%", "http_status": "%RESPONSE_CODE%",
            "response_bytes": "%BYTES_SENT%", "duration_ms": "%DURATION%",
            "correlation_id": "%REQ(X-REQUEST-ID)%", "correlation_source": "gateway"}}}}
        for level, filter_ in branches]


def build(production=False, notifications=False, *, contest=False, membership=False, quiz_moderation=False, learning=False, social=False, contest_focus=False, rankings=False, discussion=False, coding_reference=False, dashboard=False, analytics=False, system_design=False, ai=False):
    features = {None}
    if analytics:
        if not dashboard:
            raise ValueError("Analytics requires the admin dashboard")
        features.add("analytics")
    if dashboard:
        features.add("dashboard")
    if contest:
        features.add("contest")
        if contest_focus:
            features.add("contest-focus")
    if notifications:
        features.add("notifications")
    if discussion:
        if not membership:
            raise ValueError("Discussion requires Membership")
        features.add("discussion")
        if notifications:
            features.add("community-preferences")
    if rankings:
        if not (learning and contest):
            raise ValueError("Rankings require Learning and Contest")
        features.add("rankings")
    if social:
        features.add("social")
    if membership:
        features.add("membership")
    if learning:
        features.add("learning")
        if system_design:
            features.add("system-design")
    if quiz_moderation:
        features.add("quiz-moderation")
        if coding_reference and membership and learning:
            features.add("coding-reference")
    if ai:
        features.add("ai")
    inventory = [item for item in json.loads((ROOT / "routes.json").read_text())
                 if item.get("feature") in features]
    routes = [{"match": match("GET", "/envoy-health"),
               "direct_response": {"status": 200, "body": {"inline_string": "ok\n"}}}]
    routes.append({"match": match("GET", "/events/submissions/{submission_id}"),
                   "route": {"cluster": "submission-service", "timeout": "0s", "idle_timeout": "75s"}})
    for item in inventory:
        assert item["path"] == item["upstream"], "Add an explicit rewrite before changing paths"
        if rankings and item.get("rankings_query"):
            item["query"].extend(item["rankings_query"])
        route = {"name": item["method"] + " " + item["path"],
                 "match": match(item["method"], item["path"]),
                 "route": {"cluster": item["service"], "timeout": item["timeout"]},
                 "metadata": {"filter_metadata": {"envoy.filters.http.lua": {"query": item["query"]}}}}
        if item["path"] == "/events/notifications":
            route["route"]["idle_timeout"] = "75s"
        if item.get("feature") in ("quiz-moderation", "coding-reference", "dashboard", "analytics"):
            # Route headers cover upstream responses and local auth denials.
            route["response_headers_to_add"] = [{
                "header": {"key": "cache-control", "value": "no-store"},
                "append_action": "OVERWRITE_IF_EXISTS_OR_ADD",
            }]
        if item["headers"] != ["*"]:
            route["metadata"]["filter_metadata"]["envoy.filters.http.lua"]["input_headers"] = item["headers"]
        if item["auth"]:
            route["typed_per_filter_config"] = {JWT: {"@type": TYPE + "jwt_authn.v3.PerRouteConfig",
                                                       "requirement_name": "access_token"}}
            route["metadata"]["filter_metadata"]["envoy.filters.http.lua"]["protected"] = True
            route["typed_per_filter_config"]["envoy.filters.http.rbac"] = {
                "@type": TYPE + "rbac.v3.RBACPerRoute", "rbac": authorization(True)}
        routes.append(route)
    # CORS requires a route action. These matches are handled by the CORS
    # filter; a following guard rejects non-preflight OPTIONS before upstream.
    for path in dict.fromkeys(item["path"] for item in inventory):
        item = next(item for item in inventory if item["path"] == path)
        routes.append({"match": match("OPTIONS", path),
                       "route": {"cluster": item["service"], "timeout": "3s"}})
    # API/event misses must never fall through to a service prefix or Next.js.
    for prefix in ("/api/", "/events/"):
        routes.append({"match": {"prefix": prefix}, "direct_response": {"status": 404}})
    if production:
        routes += [{"match": {"prefix": "/avatars/"}, "route": {"cluster": "minio", "timeout": "30s"}},
                   {"match": {"prefix": "/"}, "route": {"cluster": "website", "timeout": "45s"}}]
    for index, route in enumerate(routes):
        route.setdefault("name", "edge_" + str(index))
    cors = {"@type": TYPE + "cors.v3.CorsPolicy",
            "allow_origin_string_match": [{"exact": "http://localhost:3000"}],
            "allow_methods": "GET,POST,PUT,PATCH,DELETE,OPTIONS",
            "allow_headers": "Origin,Authorization,Content-Type,Accept,X-Requested-With,Cookie",
            "expose_headers": "Content-Length", "allow_credentials": True, "max_age": "43200",
            "forward_not_matching_preflights": False}
    for route in routes:
        selector = route["match"]
        path = selector.get("path", selector.get("safe_regex", {}).get("regex", ""))
        if path.startswith("/api/") and "route" in route:
            route.setdefault("typed_per_filter_config", {})["envoy.filters.http.cors"] = cors
    provider = {"local_jwks": {"filename": "/etc/envoy/secrets/symmetric.json"},
                "from_cookies": ["access_token"],
                # Retain the existing non-browser integration clients too.
                "from_headers": [{"name": "Authorization", "value_prefix": "Bearer "}],
                "forward": True, "clock_skew_seconds": 60, "payload_in_metadata": "verified",
                "claim_to_headers": [{"claim_name": claim, "header_name": header} for claim, header in
                    [("sub", "x-user-id"), ("role", "x-role"), ("username", "x-username"), ("iat", "x-token-iat"), ("exp", "x-token-exp")]]}
    untrusted_headers = ("x-user-id", "x-role", "x-username", "x-token-iat", "x-token-exp", "x-client-ip",
                         "x-forwarded-for", "x-forwarded-host", "x-forwarded-proto", "x-real-ip", "forwarded")
    premium_header = ""
    if membership or learning:
        untrusted_headers += ("x-user-premium-until",)
        # Match auth.ParsePremiumUntil. JWT header mapping coerces numeric scalars to strings.
        premium_header = '''  local premium = jwt and jwt.verified and jwt.verified.premium_until
  handle:headers():remove("x-user-premium-until")
  if handle:metadata():get("protected") and type(premium) == "string" and #premium <= 12
      and premium:match("^[1-9][0-9]*$") and tonumber(premium) <= 253402300799 then
    handle:headers():replace("x-user-premium-until", premium)
  end
'''
    hcm = {"@type": "type.googleapis.com/envoy.extensions.filters.network.http_connection_manager.v3.HttpConnectionManager",
           "stat_prefix": "edge_http", "codec_type": "AUTO", "use_remote_address": True,
           # Treat the private Traefik hop as external for HCM header sanitation.
           # No downstream peer may preserve a client-selected request ID.
           "internal_address_config": {"cidr_ranges": []},
           "generate_request_id": True, "preserve_external_request_id": False,
           "request_id_extension": {"typed_config": {
               "@type": "type.googleapis.com/envoy.extensions.request_id.uuid.v3.UuidRequestIdConfig",
               "pack_trace_reason": False, "use_request_id_for_trace_sampling": False}},
           "xff_num_trusted_hops": 0, "normalize_path": True, "merge_slashes": False,
           "path_with_escaped_slashes_action": "REJECT_REQUEST",
           "common_http_protocol_options": {"idle_timeout": "75s"},
           # The previous no-op gateway returned empty 500 on its 3s deadline.
           # Only local replies are mapped; backend 4xx/5xx bodies stay intact.
           "local_reply_config": {"mappers": [
               {"filter": {"response_flag_filter": {"flags": ["UT"]}},
                "status_code": 500, "body": {"inline_string": ""}},
               {"filter": {"status_code_filter": {"comparison": {"op": "EQ", "value": {"default_value": 401, "runtime_key": "edge.local_unauthorized_status"}}}},
                "body": {"inline_string": ""}}]},
           "access_log": access_logs(),
           "route_config": {"name": "edge_routes", "virtual_hosts": [{"name": "edge", "domains": ["*"],
               "routes": routes}]},
           "http_filters": [
               {"name": "envoy.filters.http.header_mutation", "typed_config": {
                   "@type": TYPE + "header_mutation.v3.HeaderMutation", "mutations": {
                       "request_mutations": [{"remove": header} for header in untrusted_headers]}}},
               {"name": "envoy.filters.http.lua", "typed_config": {
                   "@type": TYPE + "lua.v3.Lua", "clear_route_cache": False, "default_source_code": {"filename": "/etc/envoy/edge.lua"}}},
               {"name": "envoy.filters.http.cors", "typed_config": {"@type": TYPE + "cors.v3.Cors"}},
               {"name": JWT, "typed_config": {"@type": TYPE + "jwt_authn.v3.JwtAuthentication",
                   "providers": {"access_token": provider},
                   "requirement_map": {"access_token": {"provider_name": "access_token"}}}},
               {"name": "envoy.filters.http.rbac", "typed_config": {
                   "@type": TYPE + "rbac.v3.RBAC", **authorization()}},
               {"name": "envoy.filters.http.lua", "typed_config": {
                   "@type": TYPE + "lua.v3.Lua", "clear_route_cache": False,
                   "default_source_code": {"inline_string": '''function envoy_on_request(handle)
  local edge = handle:streamInfo():dynamicMetadata():get("astracode.edge")
  local jwt = handle:streamInfo():dynamicMetadata():get("envoy.filters.http.jwt_authn")
  local exp = edge and edge.exact_exp
  if handle:metadata():get("protected") and exp and exp ~= "" and jwt and jwt.verified and jwt.verified.exp == tonumber(exp) then
    handle:headers():replace("x-token-exp", exp)
  else
    handle:headers():remove("x-token-exp")
  end
''' + premium_header + '''  if handle:headers():get(":method") == "OPTIONS" and handle:headers():get(":path"):sub(1, 5) == "/api/" then
    handle:respond({[":status"] = "404"}, "")
    return
  end

end
'''}}},
               {"name": "envoy.filters.http.router", "typed_config": {"@type": TYPE + "router.v3.Router"}}]}
    names = ["auth-service", "problem-service", "submission-service"]
    if learning:
        names.append("learning-service")
    if discussion:
        names.append("discussion-service")
    if analytics:
        names.append("analytics-service")
    if ai:
        names.append("ai-service")
    if contest:
        names.append("contest-service")
    if production:
        names += ["website", "minio"]
    if notifications:
        names.append("notification-service")
    return {"admin": {"address": {"socket_address": {"address": "127.0.0.1", "port_value": 9901}}},
            "static_resources": {"listeners": [{"name": "edge_listener",
                "address": {"socket_address": {"address": "0.0.0.0", "port_value": 8080}},
                "filter_chains": [{"filters": [{"name": "envoy.filters.network.http_connection_manager",
                                                "typed_config": hcm}]}]}],
                "clusters": [cluster(name, production) for name in names]}}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--contest-focus", action="store_true", help="Enable tab-switch routes with --contest")
    parser.add_argument("--contest", action="store_true", help="Render Contest routes")
    parser.add_argument("--notifications", action="store_true", help="Render default-off Notification routes with verified mTLS upstream")
    parser.add_argument("--discussion", action="store_true", help="Enable Discussion with Membership")
    parser.add_argument("--rankings", action="store_true", help="Enable global rankings with Learning and Contest")
    parser.add_argument("--social", action="store_true", help="Enable Auth follow routes")
    parser.add_argument("--system-design", action="store_true", help="Enable schema 4 Learning studio")
    parser.add_argument("--learning", action="store_true", help="Enable Learning and Quiz practice")
    parser.add_argument("--ai", action="store_true", help="Render default-off AI Learning Assistant route")
    parser.add_argument("--membership", action="store_true", help="Render default-off Membership routes and verified premium expiry")
    parser.add_argument("--analytics", action="store_true", help="Enable administrator activity reporting")
    parser.add_argument("--dashboard", action="store_true", help="Render administrator KPI reads")
    parser.add_argument("--coding-reference", action="store_true", help="Enable contributor coding review with Quiz moderation")
    parser.add_argument("--quiz-moderation", action="store_true", help="Render default-off S2 Quiz authoring and moderation routes")
    parser.add_argument("--output-dir", type=Path, default=ROOT, help="Destination for rendered bootstraps/inventory")
    args = parser.parse_args()
    if args.system_design and not args.learning:
        parser.error("--system-design requires --learning")
    if args.coding_reference and not (args.quiz_moderation and args.learning and args.membership):
        parser.error("Coding reference requires Quiz moderation, Learning and Membership")
    output_dir = args.output_dir.resolve()
    if (args.contest or args.notifications or args.membership or args.learning or args.quiz_moderation or args.discussion or args.rankings or args.social or args.contest_focus or args.dashboard or args.analytics or args.ai) and output_dir == ROOT:
        parser.error("Feature profiles require a separate --output-dir")
    if not args.check:
        output_dir.mkdir(parents=True, exist_ok=True)
    for production in (False, True):
        path = output_dir / ("envoy.prod.yaml" if production else "envoy.yaml")
        output = "# Generated by envoy/generate.py; edit routes.json, edge.lua or generate.py.\n" + yaml.safe_dump(
            copy.deepcopy(build(production, args.notifications, contest=args.contest, membership=args.membership,
                                quiz_moderation=args.quiz_moderation, learning=args.learning, social=args.social, contest_focus=args.contest_focus, rankings=args.rankings, discussion=args.discussion, coding_reference=args.coding_reference, dashboard=args.dashboard, analytics=args.analytics, system_design=args.system_design, ai=args.ai)), sort_keys=False, width=110)
        if args.check:
            if not path.exists() or path.read_text() != output:
                raise SystemExit(f"Stale generated configuration: {path}")
        else:
            path.write_text(output)
    inventory = json.loads((ROOT / "routes.json").read_text())
    table = """# Public API route inventory

Generated by `generate.py`. All upstream paths equal external paths, with no prefix rewrite.
Contest entries require `--contest --output-dir <separate-directory>`.
Notification entries are default-off; render them with `--notifications --output-dir <separate-directory>`.
That profile requires the documented verified-mTLS upstream certificate mounts.
Membership entries are default-off. S2 renders the selected `notification-envoy.prod.yaml`
with `--notifications --membership --output-dir <separate-directory>`. The Membership
profile strips caller-supplied `X-User-Premium-Until` and forwards only a valid signed
`premium_until` string on protected routes.
AI Learning Assistant entries are default-off; render them with `--ai --output-dir <separate-directory>`.
The route is protected and Envoy forwards the verified access token, so the assistant calls
Learning and Problem through the gateway as the signed-in user.
Quiz authoring and moderation entries are default-off. To prepare the S2 profile,
render with `--notifications --membership --quiz-moderation --output-dir <separate-directory>`.
These four operations return `Cache-Control: no-store`, including on gateway authentication denial.
Problem checks the session, contributor ownership and moderation permissions.
All protected routes accept exactly one access-token credential (cookie OR Bearer),
verify HS256 and require nonempty string `sub`/`username`, a known `role` and numeric
nonnegative integer `iat`. They propagate `sub`, `role`, `username`, `iat` into
`X-User-ID`, `X-Role`, `X-Username`, `X-Token-Iat`. Backend Redis revocation, RBAC
and ownership checks remain authoritative. Exact verified integer `exp` additionally populates `X-Token-Exp`
for Notification; malformed/missing/fractional/exponent/wide expiry produces no expiry header. Existing core
authorization decisions are unchanged. Notification independently rejects missing/expired metadata.
Public routes receive no identity headers.
Bodies and backend responses (including multiple Set-Cookie headers) pass through.
Request headers pass through after edge sanitization except the refresh allowlist
in routes.json. Query allowlists below retain repeated values and original encoding.

| Method | External / upstream path | Backend | JWT | Backend authorization | Query keys | Timeout | Special |
|---|---|---|---|---|---|---|---|
"""
    for item in inventory:
        table += "| " + " | ".join([item["method"], "`" + item["path"] + "`", item["service"],
            "Required" if item["auth"] else "Public", item["authorization"],
            ", ".join(item["query"] + [q + " (--rankings)" for q in item.get("rankings_query", [])]) or "None", item["timeout"],
            item.get("note", "Multipart streaming" if item["upload"] or item["path"].endswith("/avatar") else "")]) + " |\n"
    table += """
Additional edge routes: GET `/envoy-health` returns 200; GET
`/events/submissions/{submission_id}` goes to Submission with timeout 0 and idle
timeout 75s, preserving the ticket query. Ticket verification and ownership are
performed by Submission. Valid localhost:3000 CORS preflights are handled at the
edge for API routes only; API OPTIONS never reaches a backend. Unknown API/event routes or methods return
404. Production additionally routes `/avatars/` to MinIO (30s) and the remaining
website paths to Next.js (45s). No service health or internal gRPC endpoint is exposed.
"""
    path = output_dir / "ROUTES.md"
    if args.check:
        if not path.exists() or path.read_text() != table:
            raise SystemExit(f"Stale route inventory: {path}")
    else:
        path.write_text(table)


if __name__ == "__main__":
    main()
