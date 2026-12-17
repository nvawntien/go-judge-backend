-- Exact optional expiry metadata for Notification. Native JWT verification still authorizes the request.
-- Only preserve a canonical safe integer token from the SAME credential; never round JSON fractions/exponents.
local function exact_exp(token)
  if not token or #token > 32768 then return nil end
  local payload = token:match("^[^.]+%.([^.]+)%.[^.]+$")
  if not payload then return nil end
  local alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
  local accumulator, bits, decoded = 0, 0, {}
  for i = 1, #payload do
    local char = payload:sub(i, i)
    local index = alphabet:find(char, 1, true)
    if not index then return nil end
    accumulator = accumulator * 64 + index - 1
    bits = bits + 6
    if bits >= 8 then
      bits = bits - 8
      table.insert(decoded, string.char(math.floor(accumulator / 2 ^ bits)))
      accumulator = accumulator % 2 ^ bits
    end
  end
  local json = table.concat(decoded)
  local depth, i, found = 0, 1, nil
  while i <= #json do
    local char = json:sub(i, i)
    if char == '"' then
      local start = i
      i = i + 1
      while i <= #json do
        local next_char = json:sub(i, i)
        if next_char == "\\" then i = i + 2
        elseif next_char == '"' then break
        else i = i + 1 end
      end
      if i > #json then return nil end
      local key = json:sub(start, i)
      local after = i + 1
      while json:sub(after, after):match("%s") do after = after + 1 end
      -- Reject escaped top-level keys for optional expiry transport rather than guess duplicate-key semantics.
      if depth == 1 and json:sub(after, after) == ":" and key:find("\\", 1, true) then return nil end
      if depth == 1 and key == '"exp"' and json:sub(after, after) == ":" then
        if found then return nil end
        after = after + 1
        local finish = after
        while finish <= #json and json:sub(finish, finish) ~= "," and json:sub(finish, finish) ~= "}" do finish = finish + 1 end
        local value = json:sub(after, finish - 1):match("^%s*(.-)%s*$")
        if not value:match("^[1-9][0-9]*$") or #value > 16 or (#value == 16 and value > "9007199254740991") then return nil end
        found = value
      end
    elseif char == "{" or char == "[" then depth = depth + 1
    elseif char == "}" or char == "]" then depth = depth - 1 end
    i = i + 1
  end
  return found
end

-- Native header_mutation removes untrusted identity before this script.
-- Native RBAC requires sanitized=true before ANY request reaches an upstream.
function envoy_on_request(handle)
  local headers = handle:headers()
  local api = headers:get(":path"):sub(1, 5) == "/api/"
  handle:streamInfo():dynamicMetadata():set("astracode.edge", "options", api and headers:get(":method") == "OPTIONS")
  for _, name in ipairs({"x-user-id", "x-role", "x-username", "x-token-iat", "x-token-exp",
      "x-client-ip", "x-forwarded-for", "x-forwarded-host", "x-forwarded-proto",
      "x-forwarded-port", "x-forwarded-client-cert", "x-real-ip", "forwarded"}) do
    headers:remove(name)
  end
  local remove = {}
  for name, _ in pairs(headers) do
    if name:sub(1, 8) == "x-envoy-" then table.insert(remove, name) end
  end
  for _, name in ipairs(remove) do headers:remove(name) end
  local peer = handle:streamInfo():downstreamDirectRemoteAddress()
  local ip = peer:match("^%[([^%]]+)%]:%d+$") or peer:match("^(.*):%d+$")
  if ip then headers:replace("x-client-ip", ip) end

  -- One credential only. Never let extractor iteration order select identity.
  -- Public login/refresh and ticket-authenticated SSE keep their own contract.
  if handle:metadata():get("protected") then
    local cookies, authorizations = 0, 0
    for name, value in pairs(headers) do
      if name == "cookie" then
        for part in value:gmatch("[^;]+") do
          if part:match("^%s*access_token%s*=") then cookies = cookies + 1 end
        end
      elseif name == "authorization" then
        authorizations = authorizations + 1
        -- Envoy may coalesce duplicate HTTP/1 Authorization fields with ','.
        if value:find(",", 1, true) then authorizations = authorizations + 1 end
      end
    end
    if cookies > 1 or authorizations > 1 or (cookies > 0 and authorizations > 0) then
      handle:respond({[":status"] = "401"}, "")
      return
    end
    local token = nil
    local authorization = headers:get("authorization")
    if authorization then token = authorization:match("^Bearer (.+)$") end
    if not token then
      local cookie = headers:get("cookie") or ""
      for part in cookie:gmatch("[^;]+") do
        local value = part:match("^%s*access_token%s*=%s*([^%s]+)%s*$")
        if value then token = value end
      end
    end
    handle:streamInfo():dynamicMetadata():set("astracode.edge", "exact_exp", exact_exp(token) or "")
  end

  -- Preserve the old per-endpoint query allowlists without decoding/re-encoding
  -- values (including repeated keys, '+' and percent-encoded data).
  local allowed = handle:metadata():get("query")
  if allowed and allowed[1] ~= "*" then
    local path = headers:get(":path")
    local base, query = path:match("^([^?]*)%?(.*)$")
    if query then
      local names, kept = {}, {}
      for _, name in ipairs(allowed) do names[name] = true end
      for pair in query:gmatch("[^&]+") do
        local key = pair:match("^([^=]*)")
        key = key:gsub("%+", " "):gsub("%%(%x%x)", function(hex)
          return string.char(tonumber(hex, 16))
        end)
        if names[key] then table.insert(kept, pair) end
      end
      headers:replace(":path", base .. (#kept > 0 and "?" .. table.concat(kept, "&") or ""))
    end
  end

  local input = handle:metadata():get("input_headers")
  if input then
    local names, remove = {["x-request-id"] = true}, {}
    for _, name in ipairs(input) do names[string.lower(name)] = true end
    for name, _ in pairs(headers) do
      if name:sub(1, 1) ~= ":" and not names[name] then table.insert(remove, name) end
    end
    for _, name in ipairs(remove) do headers:remove(name) end
  end
  handle:streamInfo():dynamicMetadata():set("astracode.edge", "sanitized", true)
end

function envoy_on_response(handle)
  local metadata = handle:streamInfo():dynamicMetadata():get("astracode.edge")
  if metadata and metadata.options and handle:headers():get(":status") == "200" then
    -- The previous CORS middleware answered preflight with 204.
    handle:headers():replace(":status", "204")
    handle:headers():remove("content-length")
  end
end
