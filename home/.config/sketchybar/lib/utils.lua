local M = {}

local log_path = (os.getenv("HOME") or "") .. "/.sketchybar.log"

function M.log(msg)
  local f = io.open(log_path, "a")
  if not f then return end
  f:write(string.format("[%s] %s\n", os.date("%Y-%m-%d %H:%M:%S"), tostring(msg)))
  f:close()
end

function M.set_alpha(hex, percent)
  local h = tostring(hex or ""):gsub("^#", ""):gsub("^0[xX]", "")
  if #h == 8 then h = h:sub(-6) end  -- keep last 6 hex chars (strip alpha prefix)
  h = h:upper()
  if #h ~= 6 then h = "C6D8E4" end
  local p = math.max(0, math.min(100, tonumber(percent) or 100))
  local a = math.floor(p * 255 / 100)
  return string.format("0x%02X%s", a, h)
end

function M.shell_quote(value)
  return "'" .. tostring(value or ""):gsub("'", [['"'"']]) .. "'"
end

function M.capture(cmd)
  local p = io.popen(cmd)
  if not p then return "" end
  local out = p:read("*a") or ""
  p:close()
  return (out:gsub("%s+$", ""))
end

-- Wide (CJK/Hangul/fullwidth) glyphs take two cells, everything else one.
local function char_cells(cp)
  if (cp >= 0x1100 and cp <= 0x11FF) or (cp >= 0x3000 and cp <= 0x30FF)
      or (cp >= 0x4E00 and cp <= 0x9FFF) or (cp >= 0xAC00 and cp <= 0xD7AF)
      or (cp >= 0xFF00 and cp <= 0xFF60) then
    return 2
  end
  return 1
end

-- Cut `s` to at most `max_cells` display cells, ending with "…" when truncated.
function M.fit_cells(s, max_cells)
  s = tostring(s or "")
  local total = 0
  for _, cp in utf8.codes(s) do total = total + char_cells(cp) end
  if total <= max_cells then return s end
  local out, used = {}, 0
  for _, cp in utf8.codes(s) do
    local cells = char_cells(cp)
    if used + cells > max_cells - 1 then break end
    out[#out + 1] = utf8.char(cp)
    used = used + cells
  end
  return table.concat(out) .. "…"
end

function M.icon_width(min, max, ratio, fallback)
  local ok, displays = pcall(function() return Sbar.query("displays") end)
  if not ok or type(displays) ~= "table" then return fallback end
  -- displays is keyed by string "1", "2", … for each display index
  local first = displays["1"] or displays[1]
  if type(first) ~= "table" then return fallback end
  local w = (first.bounds and first.bounds.w) or first.width
  if type(w) ~= "number" then return fallback end
  return math.max(min, math.min(max, math.floor(w * ratio)))
end

return M
